package config

import "time"

const (
	ImageDir         = "images" // Image
	ThumbnailDir     = "images/thumbnails"
	ThumbnailWidth   = 200
	ThumbnailHeight  = 300
	ThumbnailQuality = 75
	MaxUploadSize    = 8 * 1024 * 1024 // Image size 8M
	CacheControl     = 31536000        // Static files max-age, 1 year
	MaxCacheSubjects = 1000            // Cache
)

// API Config
var QueryLimit = 50

var DefaultConfig AppConfig
var defaultCategories = []string{"book", "movie", "tv", "anime", "game"}

func init() {
	DefaultConfig = AppConfig{
		Server: ServerConfig{
			Address:    "0.0.0.0",
			Port:       8080,
			UseHTTPS:   false,
			BaseURL:    "",
			TrustProxy: false,
		},
		SessionTimeout: 7 * 24 * time.Hour,
		LoginRateLimit: LoginRateLimitConfig{
			MaxFailures:  5,
			LockDuration: 5 * time.Minute,
		},
		Pagination: PaginationConfig{
			PageSize: 10,
		},
		Categories: defaultCategories,
		API: APIConfig{
			Key:   "",
			TMDB:  "",
			NeoDB: "",
		},
	}
}

type CategoryInfo struct {
	Name        string
	Unit        string
	ActionFull  string
	ActionShort string
}

var CategoryInfoMap = map[string]CategoryInfo{
	"book": {
		Name:        "图书",
		Unit:        "本",
		ActionFull:  "阅读",
		ActionShort: "读",
	},
	"movie": {
		Name:        "电影",
		Unit:        "部",
		ActionFull:  "观看",
		ActionShort: "看",
	},
	"tv": {
		Name:        "剧集",
		Unit:        "部",
		ActionFull:  "观看",
		ActionShort: "看",
	},
	"anime": {
		Name:        "番剧",
		Unit:        "部",
		ActionFull:  "观看",
		ActionShort: "看",
	},
	"game": {
		Name:        "游戏",
		Unit:        "款",
		ActionFull:  "游玩",
		ActionShort: "玩",
	},
	"home": {
		Name: "mediaX",
	},
	"search": {
		Name: "搜索",
	},
	"series": {
		Name: "系列",
	},
	"tag": {
		Name: "标签",
	},
	"user": {
		Name: "个人档案",
	},
}
