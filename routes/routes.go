package routes

import (
	"log"
	"net/http"
	"os"

	"github.com/scenery/mediax/auth"
	"github.com/scenery/mediax/config"
	"github.com/scenery/mediax/handlers"
	"github.com/scenery/mediax/web"
)

func buildHandler() http.Handler {
	var err error

	protectedMux := http.NewServeMux()
	apiMux := http.NewServeMux()
	appMux := http.NewServeMux()

	staticFS, err = web.GetStaticFileSystem()
	if err != nil {
		log.Fatal(err)
	}

	// Image dir
	imageDir := config.ImageDir
	if _, err := os.Stat(imageDir); os.IsNotExist(err) {
		err := os.MkdirAll(imageDir, os.ModePerm)
		if err != nil {
			log.Fatalf("Failed to create image directory <%s>: %v", imageDir, err)
		}
		log.Printf("Image directory <%s> did not exist, it has been created automatically", imageDir)
	}
	imageFS := os.DirFS(imageDir)

	// Static files
	staticFileHandler := handlers.ServeStaticFiles("/static/", staticFS)
	imageFileHandler := handlers.ServeStaticFiles("/images/", imageFS)

	cachedStaticHandler := auth.CacheControlMiddleware(staticFileHandler)
	cachedImageHandler := auth.CacheControlMiddleware(imageFileHandler)

	securedStaticHandler := auth.SecurityHeadersMiddleware(cachedStaticHandler)
	securedImageHandler := auth.SecurityHeadersMiddleware(
		auth.SessionOrAPIAuthMiddleware(config.App.API.Key)(cachedImageHandler),
	)

	// Routes
	appMux.Handle("/static/", securedStaticHandler)
	appMux.Handle("/images/", securedImageHandler)
	appMux.Handle("/login", auth.SecurityHeadersMiddleware(http.HandlerFunc(handleLogin)))

	protectedMux.HandleFunc("/logout", handleLogout)
	protectedMux.HandleFunc("/", redirectToHome)
	protectedMux.HandleFunc("/home", handleHomePage)
	protectedMux.HandleFunc("/book", handleCategory)
	protectedMux.HandleFunc("/movie", handleCategory)
	protectedMux.HandleFunc("/tv", handleCategory)
	protectedMux.HandleFunc("/anime", handleCategory)
	protectedMux.HandleFunc("/game", handleCategory)

	protectedMux.HandleFunc("/book/", handleSubject)
	protectedMux.HandleFunc("/movie/", handleSubject)
	protectedMux.HandleFunc("/tv/", handleSubject)
	protectedMux.HandleFunc("/anime/", handleSubject)
	protectedMux.HandleFunc("/game/", handleSubject)

	protectedMux.HandleFunc("/add", handleAdd)
	protectedMux.HandleFunc("/add/subject", handleAddSubject)

	protectedMux.HandleFunc("/search", handleSearch)
	protectedMux.HandleFunc("/series", handleSeries)
	protectedMux.HandleFunc("/series/rename", handleRenameSeries)
	protectedMux.HandleFunc("/tag", handleTag)
	protectedMux.HandleFunc("/tag/rename", handleRenameTag)
	protectedMux.HandleFunc("/user", handleUser)

	apiMux.HandleFunc("/api/v0/collection", handlers.HandleAPI)

	appMux.Handle("/", auth.SecurityHeadersMiddleware(auth.AuthMiddleware(protectedMux)))
	appMux.Handle("/api/", auth.APIAuthMiddleware(config.App.API.Key)(apiMux))

	rootMux := http.NewServeMux()
	baseURL := config.App.Server.BaseURL
	if baseURL == "" {
		rootMux.Handle("/", appMux)
	} else {
		rootMux.Handle(baseURL+"/", http.StripPrefix(baseURL, appMux))
	}
	return rootMux
}

func setupRoutes() {
	http.Handle("/", buildHandler())
}
