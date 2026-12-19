package routes

import (
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/scenery/mediax/config"
	"github.com/scenery/mediax/dataops"
	"github.com/scenery/mediax/handlers"
	"github.com/scenery/mediax/helpers"
	"github.com/scenery/mediax/models"
)

func resolveAddCategory(subjectType string) string {
	categories := helpers.GetCategories()
	for _, cat := range categories {
		if cat == subjectType {
			return cat
		}
	}
	if len(categories) > 0 {
		return categories[0]
	}
	return ""
}

func getCategoryLinkHints(category string) (string, string, string) {
	switch category {
	case "book":
		return "book.douban.com/subject/…", "", "neodb.social/book/…"
	case "movie":
		return "movie.douban.com/subject/…", "themoviedb.org/movie/…", "neodb.social/movie/…"
	case "tv":
		return "movie.douban.com/subject/…", "themoviedb.org/tv/…", "neodb.social/tv/… · neodb.social/tv/season/…"
	case "anime":
		return "movie.douban.com/subject/…", "themoviedb.org/tv/… · themoviedb.org/movie/…", "neodb.social/tv/… · neodb.social/movie/…"
	case "game":
		return "www.douban.com/game/…", "", "neodb.social/game/…"
	default:
		return "", "", ""
	}
}

func renderAddPage(w http.ResponseWriter, subjectType, externalURL, errMsg, existingTitle, existingURL string) {
	selectedType := resolveAddCategory(subjectType)
	header := helpers.GetHeader("")

	categories := make([]models.AddCategoryOption, 0, len(header.Options))
	for _, opt := range header.Options {
		doubanHint, tmdbHint, neodbHint := getCategoryLinkHints(opt.Category)
		categories = append(categories, models.AddCategoryOption{
			Category:     opt.Category,
			CategoryName: opt.CategoryName,
			Icon:         template.HTML(helpers.GetCategoryIcon(opt.Category, "22", "currentColor")),
			Selected:     opt.Category == selectedType,
			DoubanHint:   doubanHint,
			TMDBHint:     tmdbHint,
			NeoDBHint:    neodbHint,
		})
	}

	data := models.AddView{
		Header:        header,
		PageTitle:     "添加",
		Categories:    categories,
		ExternalURL:   externalURL,
		ErrorMessage:  errMsg,
		ExistingTitle: existingTitle,
		ExistingURL:   existingURL,
		TMDBEnabled:   strings.TrimSpace(config.App.API.TMDB) != "",
	}
	renderPage(w, "add.html", data)
}

func handleAdd(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		subjectType := r.URL.Query().Get("subject_type")
		renderAddPage(w, subjectType, "", "", "", "")
	case http.MethodPost:
		handleAddMethod(w, r)
	default:
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
	}
}

func handleAddMethod(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		renderAddPage(w, "", "", fmt.Sprintf("表单解析失败: %v", err), "", "")
		return
	}

	subjectType := strings.TrimSpace(r.FormValue("subject_type"))
	if valid, _ := handlers.ValidateSubjectType(subjectType); !valid {
		renderAddPage(w, "", strings.TrimSpace(r.FormValue("external_url")), "请先选择有效的条目分类", "", "")
		return
	}

	rawURL := strings.TrimSpace(r.FormValue("external_url"))
	externalURL := normalizeExternalURL(rawURL)

	if externalURL == "" {
		manualAdd(w, subjectType)
		return
	}

	existing, err := handlers.FindSubjectByExternalURL(externalURL)
	if err != nil {
		renderAddPage(w, subjectType, externalURL, fmt.Sprintf("查询已有条目失败: %v", err), "", "")
		return
	}
	if existing != nil {
		existingURL := helpers.WithBaseURL(fmt.Sprintf("/%s/%s", existing.SubjectType, existing.UUID))
		renderAddPage(w, subjectType, externalURL, "该链接对应的条目已存在：", existing.Title, existingURL)
		return
	}

	if err := autoAdd(w, subjectType, externalURL); err != nil {
		renderAddPage(w, subjectType, externalURL, err.Error(), "", "")
	}
}

func manualAdd(w http.ResponseWriter, subjectType string) {
	var subject models.Subject
	subject.SubjectType = subjectType
	subject.Status = 1
	subject.Rating = 0
	subject.MarkDate = time.Now().Format("2006-01-02")
	data := processManageHTML("添加"+helpers.GetSubjectTypeName(subjectType), 3, subject)
	renderPage(w, "manage.html", data)
}

func autoAdd(w http.ResponseWriter, subjectType, externalURL string) error {
	subjectID, apiTarget, err := processExternalURL(externalURL, subjectType)
	if err != nil {
		return err
	}

	subject, metaTags, err := dataops.FetchMediaInfo(subjectType, subjectID, apiTarget, externalURL)
	if err != nil {
		return err
	}

	suggestedSeries := strings.TrimSpace(subject.Series)
	subject.Series = ""
	subject.ExternalURL = externalURL
	subject.SubjectType = subjectType
	subject.Status = 1
	subject.Rating = 0
	subject.MarkDate = time.Now().Format("2006-01-02")
	data := processManageHTML("添加"+helpers.GetSubjectTypeName(subjectType), 4, subject, metaTags...)
	if data.SeriesValue == "" {
		if suggestedSeries != "" {
			data.SeriesValue = suggestedSeries
		} else {
			data.SeriesValue = handlers.InferSeriesFromTitle(subject.Title)
		}
	}
	renderPage(w, "manage.html", data)
	return nil
}

func handleAddSubject(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}

	subjectURL, err := handlers.ManageSubject(w, r, "")
	if err != nil {
		handleError(w, fmt.Sprint(err), "add", 500)
		return
	}

	http.Redirect(w, r, subjectURL, http.StatusSeeOther)
}

var (
	tmdbURLPattern      = regexp.MustCompile(`^https?://(?:www\.)?themoviedb\.org/(movie|tv)/(\d+)(?:-[^/?#]*)?/?(?:[?#].*)?$`)
	neodbURLPattern     = regexp.MustCompile(`^https?://(?:www\.)?neodb\.social/(book|movie|tv/season|tv|game)/([A-Za-z0-9_-]+)/?(?:[?#].*)?$`)
	doubanMobileSubjRe  = regexp.MustCompile(`^https?://m\.douban\.com/(book|movie)/subject/(\d+)/?(?:[?#].*)?$`)
	doubanMobileGameRe  = regexp.MustCompile(`^https?://m\.douban\.com/game/(\d+)/?(?:[?#].*)?$`)
	doubanDesktopSubjRe = regexp.MustCompile(`^https?://(book|movie)\.douban\.com/subject/(\d+)/?(?:[?#].*)?$`)
	doubanDesktopGameRe = regexp.MustCompile(`^https?://www\.douban\.com/game/(\d+)/?(?:[?#].*)?$`)
	bangumiURLPattern   = regexp.MustCompile(`^https?://(?:www\.)?(bgm\.tv|bangumi\.tv|chii\.in)/subject/(\d+)/?(?:[?#].*)?$`)
)

func normalizeExternalURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if matches := tmdbURLPattern.FindStringSubmatch(trimmed); len(matches) == 3 {
		return fmt.Sprintf("https://www.themoviedb.org/%s/%s", matches[1], matches[2])
	}
	if matches := neodbURLPattern.FindStringSubmatch(trimmed); len(matches) == 3 {
		return fmt.Sprintf("https://neodb.social/%s/%s", matches[1], matches[2])
	}
	if matches := doubanMobileSubjRe.FindStringSubmatch(trimmed); len(matches) == 3 {
		return fmt.Sprintf("https://%s.douban.com/subject/%s", matches[1], matches[2])
	}
	if matches := doubanMobileGameRe.FindStringSubmatch(trimmed); len(matches) == 2 {
		return fmt.Sprintf("https://www.douban.com/game/%s", matches[1])
	}
	if matches := doubanDesktopSubjRe.FindStringSubmatch(trimmed); len(matches) == 3 {
		return fmt.Sprintf("https://%s.douban.com/subject/%s", matches[1], matches[2])
	}
	if matches := doubanDesktopGameRe.FindStringSubmatch(trimmed); len(matches) == 2 {
		return fmt.Sprintf("https://www.douban.com/game/%s", matches[1])
	}
	if matches := bangumiURLPattern.FindStringSubmatch(trimmed); len(matches) == 3 {
		host := matches[1]
		if host == "chii.in" {
			host = "bgm.tv"
		}
		return fmt.Sprintf("https://%s/subject/%s", host, matches[2])
	}
	return trimmed
}

func processExternalURL(externalURL string, subjectType string) (string, string, error) {
	externalURL = normalizeExternalURL(externalURL)

	if matches := tmdbURLPattern.FindStringSubmatch(externalURL); len(matches) == 3 {
		mediaType, subjectID := matches[1], matches[2]
		switch subjectType {
		case "movie":
			if mediaType != "movie" {
				return "", "", errors.New("invalid TMDB URL for movie: expected https://www.themoviedb.org/movie/<id>")
			}
			return subjectID, "tmdb_movie", nil
		case "tv":
			if mediaType != "tv" {
				return "", "", errors.New("invalid TMDB URL for tv: expected https://www.themoviedb.org/tv/<id>")
			}
			return subjectID, "tmdb_tv", nil
		case "anime":
			if mediaType == "movie" {
				return subjectID, "tmdb_movie", nil
			}
			return subjectID, "tmdb_tv", nil
		default:
			return "", "", errors.New("TMDB is only supported for movie, tv, and anime")
		}
	}

	if matches := neodbURLPattern.FindStringSubmatch(externalURL); len(matches) == 3 {
		mediaType, itemUUID := matches[1], matches[2]
		switch subjectType {
		case "book":
			if mediaType != "book" {
				return "", "", errors.New("invalid NeoDB URL for book: expected https://neodb.social/book/<id>")
			}
			return itemUUID, "neodb_book", nil
		case "movie":
			if mediaType != "movie" {
				return "", "", errors.New("invalid NeoDB URL for movie: expected https://neodb.social/movie/<id>")
			}
			return itemUUID, "neodb_movie", nil
		case "tv":
			if mediaType == "tv" {
				return itemUUID, "neodb_tv", nil
			}
			if mediaType == "tv/season" {
				return itemUUID, "neodb_tv_season", nil
			}
			return "", "", errors.New("invalid NeoDB URL for tv: expected https://neodb.social/tv/<id>")
		case "anime":
			switch mediaType {
			case "tv":
				return itemUUID, "neodb_tv", nil
			case "tv/season":
				return itemUUID, "neodb_tv_season", nil
			case "movie":
				return itemUUID, "neodb_movie", nil
			default:
				return "", "", errors.New("invalid NeoDB URL for anime: expected /tv/ or /movie/")
			}
		case "game":
			if mediaType != "game" {
				return "", "", errors.New("invalid NeoDB URL for game: expected https://neodb.social/game/<id>")
			}
			return itemUUID, "neodb_game", nil
		default:
			return "", "", errors.New("unknown subject type")
		}
	}

	var subjectID string
	var apiTarget string

	pattern := regexp.MustCompile(`^https://(?:(?:www|book|movie)\.douban\.com|(?:bgm|bangumi)\.tv)/(?:game|subject)/(\d+)/?$`)
	matched := pattern.MatchString(externalURL)
	if !matched {
		return "", "", errors.New("bad request: invalid link format")
	}

	matches := pattern.FindStringSubmatch(externalURL)
	if len(matches) <= 1 {
		return "", "", errors.New("url does not contain a valid subject ID")
	}
	subjectID = matches[1]

	u, err := url.Parse(externalURL)
	if err != nil {
		return "", "", err
	}
	urlHost := strings.Split(u.Hostname(), ":")[0]

	var validHosts []string
	switch subjectType {
	case "book":
		validHosts = []string{"book.douban.com", "bgm.tv", "bangumi.tv"}
	case "movie":
		validHosts = []string{"movie.douban.com", "bgm.tv", "bangumi.tv"}
	case "tv":
		validHosts = []string{"movie.douban.com", "bgm.tv", "bangumi.tv"}
	case "anime":
		validHosts = []string{"movie.douban.com", "bgm.tv", "bangumi.tv"}
	case "game":
		validHosts = []string{"www.douban.com", "bgm.tv", "bangumi.tv"}
	default:
		return "", "", errors.New("unknown subject type")
	}

	isValidHost := false
	for _, host := range validHosts {
		if urlHost == host {
			isValidHost = true
			break
		}
	}
	if !isValidHost {
		return "", "", errors.New("invalid URL for the given subject type. Supported hosts: " + strings.Join(validHosts, ", "))
	}

	if strings.Contains(externalURL, "douban") {
		apiTarget = "douban"
	} else {
		apiTarget = "bangumi"
	}

	return subjectID, apiTarget, nil
}
