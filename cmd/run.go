package cmd

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/scenery/mediax/auth"
	"github.com/scenery/mediax/config"
	"github.com/scenery/mediax/database"
	"github.com/scenery/mediax/dataops"
	"github.com/scenery/mediax/helpers"
	"github.com/scenery/mediax/routes"
	"github.com/scenery/mediax/version"
	"golang.org/x/crypto/bcrypt"
)

func Execute() {
	configPath := flag.String("config", "config.json", "指定配置文件路径")
	devMode := flag.Bool("dev", false, "本地开发模式：仅监听回环地址并免登录（勿用于生产环境）")
	versionFlag := flag.Bool("version", false, "显示 mediaX 版本信息")
	bcryptFlag := flag.String("bcrypt", "", "生成 bcrypt 加密后的密码")
	apiKey := flag.Bool("api-key", false, "生成一个新的 API Key 及其哈希值")
	importType := flag.String("import", "", "导入数据来源: bangumi, douban 或 mediax")
	filePath := flag.String("file", "", "导入文件的相对路径")
	downloadImage := flag.Bool("download-image", false, "可选，导入数据时是否下载图片")
	exportType := flag.String("export", "", "导出数据: all, book, movie, tv, anime, game")
	limit := flag.Int("limit", -1, "可选，指定导出的数量，默认导出所有数据")
	generateThumbnails := flag.Bool("generate-thumbnail", false, "生成所有条目封面的缩略图")

	flag.Usage = func() {
		fmt.Println("Document: https://github.com/scenery/mediax/README.md")
		fmt.Println("\nAvailable parameters:")
		flag.PrintDefaults()
	}

	flag.Parse()

	if flag.NFlag() == 0 {
		log.Println("Info: No arguments provided. Loading default config file.")
		err := config.LoadConfig("config.json")
		if err != nil {
			log.Printf("Error loading default config: %v\n", err)
			os.Exit(1)
		}
		startServer(config.App.Server.Port, false)
		return
	}

	usedFlags := map[string]bool{}
	flag.Visit(func(f *flag.Flag) {
		usedFlags[f.Name] = true
	})

	if *versionFlag {
		if len(usedFlags) > 1 {
			fmt.Println("Error: --version flag must be used alone.")
			os.Exit(1)
		}
		fmt.Println("mediaX", version.Version)
		os.Exit(0)
	}

	if usedFlags["config"] || usedFlags["dev"] {
		for name := range usedFlags {
			if name != "config" && name != "dev" {
				fmt.Println("Error: --config and --dev can only be used together or alone.")
				os.Exit(1)
			}
		}
		err := config.LoadConfig(*configPath)
		if err != nil {
			fmt.Println("Error loading config:", err)
			os.Exit(1)
		}
		startServer(config.App.Server.Port, *devMode)
		return
	}

	if usedFlags["bcrypt"] {
		if len(usedFlags) > 1 {
			fmt.Println("Error: --bcrypt flag must be used alone.")
			flag.Usage()
			os.Exit(1)
		}
		password := *bcryptFlag
		if password == "" {
			fmt.Println("Error: --bcrypt requires a password value.")
			flag.Usage()
			os.Exit(1)
		}

		if len(password) < 4 || len(password) > 64 {
			fmt.Println("Error: Password length must be between 4 and 64 characters.")
			os.Exit(1)
		}

		hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			fmt.Println("Error generating bcrypt hash:", err)
			os.Exit(1)
		}

		fmt.Printf("{bcrypt}%s\n", string(hashedPassword))
		os.Exit(0)
	}

	if *apiKey {
		if len(usedFlags) > 1 {
			fmt.Println("Error: --api-key flag must be used alone.")
			os.Exit(1)
		}

		keyLength := 32
		randomBytes, err := helpers.GenerateRandomBytes(keyLength)
		if err != nil {
			log.Fatalf("Failed to generate random bytes for API key: %v", err)
		}
		apiKeyBase64 := base64.URLEncoding.EncodeToString(randomBytes)

		var apiKeyHash string
		hasher := sha256.New()
		hasher.Write([]byte(apiKeyBase64))
		apiKeyHash = base64.StdEncoding.EncodeToString(hasher.Sum(nil))

		fmt.Println("------- Generated API Key -------")
		fmt.Printf("API Key: %s\n", apiKeyBase64)
		fmt.Printf("Hashed API Key: %s\n", apiKeyHash)
		fmt.Println("---------------------------------")
		fmt.Println("Instructions: Copy the 'Hashed API Key' value to your config.json file.")
		fmt.Println("You will use the 'API Key' value when making API requests.")

		os.Exit(0)
	}

	if *generateThumbnails {
		if len(usedFlags) > 1 {
			fmt.Println("Error: --generate-thumbnail flag must be used alone.")
			os.Exit(1)
		}

		database.InitDB()
		defer database.CloseDB()
		dataops.GenerateThumbnailFlag()
		return
	}

	if *importType != "" {
		if *filePath == "" {
			fmt.Println("Error: File path (relative path) is required for data import")
			flag.Usage()
			os.Exit(1)
		}
		database.InitDB()
		defer database.CloseDB()
		err := dataops.ImportFromJSON(*importType, *filePath, *downloadImage)
		if err != nil {
			fmt.Println("Error during import:", err)
			database.CloseDB()
			os.Exit(1)
		}
		return
	}
	if *downloadImage && *importType == "" {
		fmt.Println("Error: --download-image is only supported during import")
		flag.Usage()
		os.Exit(1)
	}

	if *exportType != "" {
		database.InitDB()
		defer database.CloseDB()
		err := dataops.ExportToJSON(*exportType, *limit)
		if err != nil {
			fmt.Println("Error during export:", err)
			database.CloseDB()
			os.Exit(1)
		}
		return
	}
}

func startServer(port int, devMode bool) {
	auth.SetDevMode(devMode)

	listenAddr := config.App.Server.Address
	if devMode {
		ip := net.ParseIP(listenAddr)
		if ip == nil || !ip.IsLoopback() {
			listenAddr = "127.0.0.1"
		}
	}

	database.InitDB()
	dataops.CleanTempImages(24 * time.Hour)
	routes.Init()

	address := net.JoinHostPort(listenAddr, fmt.Sprintf("%d", port))
	fmt.Print(`
                    _ _      __  __
 _ __ ___   ___  __| (_) __ _\ \/ /
| '_   _ \ / _ \/ _  | |/ _  |\  / 
| | | | | |  __/ (_| | | (_| |/  \ 
|_| |_| |_|\___|\__,_|_|\__,_/_/\_\  by ATP

`)
	fmt.Printf("mediaX %s is running at: http://%s%s\n", version.Version, address, config.App.Server.BaseURL)
	if devMode {
		log.Printf("WARNING: Running in --dev mode (authentication disabled, bound to loopback %s only). Do NOT use in production.", listenAddr)
	}
	server := &http.Server{
		Addr:              address,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		errCh <- server.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			_ = database.CloseDB()
			log.Fatalf("mediaX failed to start: %v", err)
		}
	case <-ctx.Done():
		log.Println("Shutting down mediaX...")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("Warning: HTTP server graceful shutdown failed: %v", err)
		}
		if err := database.CloseDB(); err != nil {
			log.Printf("Warning: failed to close database cleanly: %v", err)
		}
		log.Println("mediaX stopped.")
	}
}
