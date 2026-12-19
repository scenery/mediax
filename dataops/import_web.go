package dataops

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/scenery/mediax/config"
	"github.com/scenery/mediax/models"
)

var (
	TMDBAPIBaseURL   = "https://api.themoviedb.org"
	TMDBImageBaseURL = "https://image.tmdb.org/t/p/w780"
	NeoDBAPIBaseURL  = "https://neodb.social"
)

func FetchMediaInfo(subjectType, subjectID, apiTarget, externalURL string) (models.Subject, []string, error) {
	data, imageURL, metaTags, err := FetchMediaMetadata(subjectType, subjectID, apiTarget)
	if err != nil {
		return data, nil, err
	}

	PreDownloadImage(imageURL, externalURL)

	return data, metaTags, nil
}

func FetchMediaMetadata(subjectType, subjectID, apiTarget string) (models.Subject, string, []string, error) {
	const doubanAPIHost = "frodo.douban.com"
	const doubanAPIToken = "0ac44ae016490db2204ce0a042db2916"
	const bangumiAPIHost = "api.bgm.tv"
	// const bangumiAPIToken = ""
	var headers map[string]string
	var data models.Subject
	var imageURL string
	var metaTags []string
	var err error
	var requestURL string

	switch apiTarget {
	case "douban":
		var apiSubjectType string
		if subjectType == "book" {
			apiSubjectType = "book"
		} else if subjectType == "game" {
			apiSubjectType = "game"
		} else {
			apiSubjectType = "movie"
		}
		apiURL := fmt.Sprintf("https://%s/api/v2/%s/%s", doubanAPIHost, apiSubjectType, subjectID)
		params := fmt.Sprintf("?apiKey=%s", doubanAPIToken)
		requestURL = apiURL + params
		headers = map[string]string{
			"Host":       doubanAPIHost,
			"User-Agent": "Mozilla/5.0 (iPhone; CPU iPhone OS 15_3 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148 MicroMessenger/8.0.16(0x18001023) NetType/WIFI Language/zh_CN",
			"Referer":    "https://servicewechat.com/wx2f9b06c1de1ccfca/84/page-frame.html",
		}
		data, imageURL, err = getDoubanData(subjectType, requestURL, headers)
		if err != nil {
			return data, "", nil, err
		}
	case "bangumi":
		requestURL = fmt.Sprintf("https://%s/v0/subjects/%s", bangumiAPIHost, subjectID)
		headers = map[string]string{
			"Accept":     "application/json",
			"User-Agent": "Mozilla/5.0",
		}
		data, imageURL, metaTags, err = getBangumiData(subjectType, requestURL, headers)
		if err != nil {
			return data, "", nil, err
		}
	case "tmdb_movie", "tmdb_tv":
		data, imageURL, metaTags, err = getTMDBData(subjectType, apiTarget, subjectID)
		if err != nil {
			return data, "", nil, err
		}
	case "neodb_book", "neodb_movie", "neodb_tv", "neodb_tv_season", "neodb_game":
		data, imageURL, metaTags, err = getNeoDBData(subjectType, apiTarget, subjectID)
		if err != nil {
			return data, "", nil, err
		}
	default:
		return data, "", nil, fmt.Errorf("wrong subject type: %s", subjectType)
	}

	return data, imageURL, metaTags, nil
}

func getDoubanData(subjectType, requestURL string, headers map[string]string) (models.Subject, string, error) {
	subject := models.Subject{}
	var imageURL string
	var err error

	jsonData, err := requestAPI(requestURL, headers)
	if err != nil {
		return subject, imageURL, err
	}

	var doubanSubject interface{}
	switch subjectType {
	case "book":
		doubanSubject = &models.DoubanBookSubject{}
	case "game":
		doubanSubject = &models.DoubanGameSubject{}
	default:
		doubanSubject = &models.DoubanMovieSubject{}
	}

	if err := json.Unmarshal(jsonData, doubanSubject); err != nil {
		return subject, imageURL, err
	}

	var (
		title    string
		altTitle string
		creator  string
		press    string
		pubDate  string
		summary  string
	)

	switch subject := doubanSubject.(type) {
	case *models.DoubanBookSubject:
		title = subject.Title
		altTitle = subject.AltTitle
		creator = joinStringsWithSlash(subject.Author)
		press = joinStringsWithSlash(subject.Press)
		pubDate = getFirstPubdate(subject.PubDate)
		summary = subject.Intro
		imageURL = subject.Cover.Normal
	case *models.DoubanMovieSubject:
		title = subject.Title
		altTitle = subject.AltTitle
		creator = getCreator(subject.Directors)
		tagParts := strings.Split(subject.CardSubtitle, " / ")
		if len(tagParts) > 1 {
			press = tagParts[1]
		} else {
			press = ""
		}
		pubDate = getFirstPubdate(subject.PubDate)
		summary = subject.Intro
		imageURL = subject.Cover.Normal
	case *models.DoubanGameSubject:
		if strings.Contains(subject.Title, subject.TitleCN) {
			title = subject.TitleCN
			altTitle = strings.TrimSpace(strings.Replace(subject.Title, subject.TitleCN, "", 1))
		} else {
			title = subject.Title
			altTitle = subject.TitleCN
		}
		creator = joinStringsWithSlash(subject.Developer)
		press = joinStringsWithSlash(subject.Publisher)
		pubDate = subject.ReleaseDate
		summary = subject.Intro
		imageURL = subject.Cover.Normal
	}

	subject = models.Subject{
		Title:    title,
		AltTitle: altTitle,
		Creator:  creator,
		Press:    press,
		Summary:  summary,
		PubDate:  pubDate,
	}

	return subject, imageURL, err
}

func getBangumiData(subjectType, requestURL string, headers map[string]string) (models.Subject, string, []string, error) {
	subject := models.Subject{}
	var imageURL string
	var err error

	jsonSubject, err := requestAPI(requestURL, headers)
	if err != nil {
		return subject, imageURL, nil, err
	}

	var bangumiSubject models.BangumiSubjectDetail
	err = json.Unmarshal(jsonSubject, &bangumiSubject)
	if err != nil {
		fmt.Println(err)
		return subject, imageURL, nil, err
	}

	var (
		title    string
		altTitle string
		creator  string
		press    string
		pubDate  string
		summary  string
	)

	switch subjectType {
	case "anime":
		creator, press = extractInfobox(bangumiSubject.Infobox, "导演", "製作")
	case "game":
		creator, press = extractInfobox(bangumiSubject.Infobox, "游戏开发商", "发行")
	case "book":
		creator, press = extractInfobox(bangumiSubject.Infobox, "作者", "出版社")
	default:
		creator, press = extractInfobox(bangumiSubject.Infobox, "导演", "国家/地区")
	}

	title, altTitle = getBangumiTitle(bangumiSubject.Name, bangumiSubject.NameCN)
	pubDate = bangumiSubject.Date
	summary = bangumiSubject.Summary
	imageURL = bangumiSubject.Images.Common

	subject = models.Subject{
		SubjectType: getBangumiType(bangumiSubject.Type),
		Title:       title,
		AltTitle:    altTitle,
		Creator:     creator,
		Press:       press,
		Summary:     summary,
		PubDate:     pubDate,
		ExternalURL: fmt.Sprintf("https://bgm.tv/subject/%d", bangumiSubject.ID),
	}

	topTags := make([]string, 0, 5)
	for _, tag := range bangumiSubject.Tags {
		if isNoisyCandidateTag(tag.Name) {
			continue
		}
		topTags = append(topTags, tag.Name)
		if len(topTags) >= 5 {
			break
		}
	}
	candidateTags := filterCandidateTags(0, bangumiSubject.MetaTags, topTags)

	return subject, imageURL, candidateTags, nil
}

func extractInfobox(infobox []models.Infobox, creatorKey, pressKey string) (string, string) {
	var creator, press string
	for _, item := range infobox {
		if creator != "" && press != "" {
			break
		}
		switch item.Key {
		case creatorKey:
			if value, ok := item.Value.(string); ok {
				creator = value
			}
		case pressKey:
			if value, ok := item.Value.(string); ok {
				if pressKey == "製作" && strings.Contains(value, "；") {
					press = strings.Split(value, "；")[0]
				} else {
					press = value
				}
			}
		}
	}
	return creator, press
}

var tmdbCountryNames = map[string]string{
	"CN": "中国大陆",
	"HK": "中国香港",
	"TW": "中国台湾",
	"JP": "日本",
	"KR": "韩国",
	"US": "美国",
	"GB": "英国",
	"FR": "法国",
	"DE": "德国",
	"IT": "意大利",
	"ES": "西班牙",
	"CA": "加拿大",
	"AU": "澳大利亚",
	"NZ": "新西兰",
	"IN": "印度",
	"RU": "俄罗斯",
	"SU": "苏联",
	"SE": "瑞典",
	"DK": "丹麦",
	"NO": "挪威",
	"FI": "芬兰",
	"NL": "荷兰",
	"BE": "比利时",
	"CH": "瑞士",
	"AT": "奥地利",
	"PL": "波兰",
	"CZ": "捷克",
	"IE": "爱尔兰",
	"PT": "葡萄牙",
	"BR": "巴西",
	"MX": "墨西哥",
	"AR": "阿根廷",
	"TH": "泰国",
	"SG": "新加坡",
	"MY": "马来西亚",
	"VN": "越南",
	"ID": "印度尼西亚",
	"PH": "菲律宾",
	"IR": "伊朗",
	"TR": "土耳其",
	"IL": "以色列",
	"ZA": "南非",
}

func buildTMDBRequest(mediaType, subjectID, language string, withCredits bool, token string) (string, map[string]string) {
	headers := map[string]string{
		"Accept":     "application/json",
		"User-Agent": "Mozilla/5.0",
	}
	params := url.Values{}
	params.Set("language", language)
	if withCredits {
		params.Set("append_to_response", "credits")
	}

	// 兼容 TMDB v3 Read Access Token（JWT）与传统 API Key
	if strings.Contains(token, ".") || len(token) > 40 {
		headers["Authorization"] = "Bearer " + token
	} else {
		params.Set("api_key", token)
	}

	baseURL := strings.TrimRight(TMDBAPIBaseURL, "/")
	reqURL := fmt.Sprintf("%s/3/%s/%s?%s", baseURL, mediaType, subjectID, params.Encode())
	return reqURL, headers
}

func getTMDBData(subjectType, apiTarget, subjectID string) (models.Subject, string, []string, error) {
	token := strings.TrimSpace(config.App.API.TMDB)
	if token == "" {
		return models.Subject{}, "", nil, errors.New("api.tmdb is not configured in config.json")
	}

	mediaType := "movie"
	if apiTarget == "tmdb_tv" {
		mediaType = "tv"
	}

	reqURL, headers := buildTMDBRequest(mediaType, subjectID, "zh-CN", true, token)
	jsonData, err := requestAPI(reqURL, headers)
	if err != nil {
		return models.Subject{}, "", nil, err
	}

	if mediaType == "movie" {
		return parseTMDBMovieData(subjectType, subjectID, token, jsonData)
	}
	return parseTMDBTVData(subjectType, subjectID, token, jsonData)
}

func parseTMDBMovieData(subjectType, subjectID, token string, jsonData []byte) (models.Subject, string, []string, error) {
	var movie models.TMDBMovieDetail
	if err := json.Unmarshal(jsonData, &movie); err != nil {
		return models.Subject{}, "", nil, err
	}

	title := strings.TrimSpace(movie.Title)
	altTitle := strings.TrimSpace(movie.OriginalTitle)
	summary := strings.TrimSpace(movie.Overview)
	posterPath := strings.TrimSpace(movie.PosterPath)
	genres := movie.Genres
	series := ""
	if movie.BelongsToCollection != nil {
		series = cleanTMDBCollectionName(movie.BelongsToCollection.Name)
	}

	needFallback := title == "" || summary == "" || posterPath == "" || len(genres) == 0 ||
		(movie.BelongsToCollection != nil && series == "")
	if needFallback {
		enURL, enHeaders := buildTMDBRequest("movie", subjectID, "en-US", false, token)
		if enData, err := requestAPI(enURL, enHeaders); err == nil {
			var enMovie models.TMDBMovieDetail
			if err := json.Unmarshal(enData, &enMovie); err == nil {
				if title == "" {
					title = strings.TrimSpace(enMovie.Title)
				}
				if summary == "" {
					summary = strings.TrimSpace(enMovie.Overview)
				}
				if posterPath == "" {
					posterPath = strings.TrimSpace(enMovie.PosterPath)
				}
				if len(genres) == 0 && len(enMovie.Genres) > 0 {
					genres = enMovie.Genres
				}
				if series == "" && enMovie.BelongsToCollection != nil {
					series = cleanTMDBCollectionName(enMovie.BelongsToCollection.Name)
				}
			}
		} else {
			log.Printf("TMDB en-US fallback failed for movie/%s: %v", subjectID, err)
		}
	}

	if title == "" {
		title = altTitle
		altTitle = ""
	} else if altTitle == title {
		altTitle = ""
	}

	creator := extractTMDBCrewNames(movie.Credits.Crew, []string{"Director"}, 5)
	var press string
	if subjectType == "anime" {
		press = extractTMDBCompanyNames(movie.ProductionCompanies, 3)
		if press == "" {
			press = extractTMDBCountries(movie.ProductionCountries, nil)
		}
	} else {
		press = extractTMDBCountries(movie.ProductionCountries, nil)
	}

	imageURL := ""
	if posterPath != "" {
		imageURL = strings.TrimRight(TMDBImageBaseURL, "/") + posterPath
	}

	tags := extractTMDBGenreNames(genres)
	subject := models.Subject{
		SubjectType: subjectType,
		Title:       title,
		AltTitle:    altTitle,
		Series:      series,
		Creator:     creator,
		Press:       press,
		Summary:     summary,
		PubDate:     strings.TrimSpace(movie.ReleaseDate),
		ExternalURL: fmt.Sprintf("https://www.themoviedb.org/movie/%s", subjectID),
	}

	return subject, imageURL, tags, nil
}

func parseTMDBTVData(subjectType, subjectID, token string, jsonData []byte) (models.Subject, string, []string, error) {
	var tv models.TMDBTVDetail
	if err := json.Unmarshal(jsonData, &tv); err != nil {
		return models.Subject{}, "", nil, err
	}

	title := strings.TrimSpace(tv.Name)
	altTitle := strings.TrimSpace(tv.OriginalName)
	summary := strings.TrimSpace(tv.Overview)
	posterPath := strings.TrimSpace(tv.PosterPath)
	genres := tv.Genres

	needFallback := title == "" || summary == "" || posterPath == "" || len(genres) == 0
	if needFallback {
		enURL, enHeaders := buildTMDBRequest("tv", subjectID, "en-US", false, token)
		if enData, err := requestAPI(enURL, enHeaders); err == nil {
			var enTV models.TMDBTVDetail
			if err := json.Unmarshal(enData, &enTV); err == nil {
				if title == "" {
					title = strings.TrimSpace(enTV.Name)
				}
				if summary == "" {
					summary = strings.TrimSpace(enTV.Overview)
				}
				if posterPath == "" {
					posterPath = strings.TrimSpace(enTV.PosterPath)
				}
				if len(genres) == 0 && len(enTV.Genres) > 0 {
					genres = enTV.Genres
				}
			}
		} else {
			log.Printf("TMDB en-US fallback failed for tv/%s: %v", subjectID, err)
		}
	}

	if title == "" {
		title = altTitle
		altTitle = ""
	} else if altTitle == title {
		altTitle = ""
	}

	creator := extractTMDBPersonNames(tv.CreatedBy, 5)
	if creator == "" {
		creator = extractTMDBCrewNames(tv.Credits.Crew, []string{"Director", "Series Director"}, 5)
	}

	var press string
	if subjectType == "anime" {
		press = extractTMDBCompanyNames(tv.ProductionCompanies, 3)
		if press == "" {
			press = extractTMDBCountries(tv.ProductionCountries, tv.OriginCountry)
		}
	} else {
		press = extractTMDBCountries(tv.ProductionCountries, tv.OriginCountry)
	}

	imageURL := ""
	if posterPath != "" {
		imageURL = strings.TrimRight(TMDBImageBaseURL, "/") + posterPath
	}

	tags := extractTMDBGenreNames(genres)
	subject := models.Subject{
		SubjectType: subjectType,
		Title:       title,
		AltTitle:    altTitle,
		Creator:     creator,
		Press:       press,
		Summary:     summary,
		PubDate:     strings.TrimSpace(tv.FirstAirDate),
		ExternalURL: fmt.Sprintf("https://www.themoviedb.org/tv/%s", subjectID),
	}

	return subject, imageURL, tags, nil
}

func cleanTMDBCollectionName(raw string) string {
	name := strings.TrimSpace(raw)
	if name == "" {
		return ""
	}
	for _, suffix := range []string{"（系列）", "(系列)", " 系列", "系列"} {
		if strings.HasSuffix(name, suffix) {
			trimmed := strings.TrimSpace(strings.TrimSuffix(name, suffix))
			if trimmed != "" {
				return trimmed
			}
		}
	}
	lower := strings.ToLower(name)
	if strings.HasSuffix(lower, " collection") {
		trimmed := strings.TrimSpace(name[:len(name)-len(" collection")])
		if trimmed != "" {
			return trimmed
		}
	}
	return name
}

func extractTMDBPersonNames(people []models.TMDBPerson, limit int) string {
	var names []string
	seen := make(map[string]struct{})
	for _, p := range people {
		name := strings.TrimSpace(p.Name)
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		names = append(names, name)
		if limit > 0 && len(names) >= limit {
			break
		}
	}
	return joinStringsWithSlash(names)
}

func extractTMDBCrewNames(crew []models.TMDBPerson, jobs []string, limit int) string {
	allowed := make(map[string]struct{}, len(jobs))
	for _, j := range jobs {
		allowed[j] = struct{}{}
	}
	var names []string
	seen := make(map[string]struct{})
	for _, p := range crew {
		if _, ok := allowed[p.Job]; !ok {
			continue
		}
		name := strings.TrimSpace(p.Name)
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		names = append(names, name)
		if limit > 0 && len(names) >= limit {
			break
		}
	}
	return joinStringsWithSlash(names)
}

func extractTMDBCompanyNames(companies []models.TMDBCompany, limit int) string {
	var names []string
	seen := make(map[string]struct{})
	for _, c := range companies {
		name := strings.TrimSpace(c.Name)
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		names = append(names, name)
		if limit > 0 && len(names) >= limit {
			break
		}
	}
	return joinStringsWithSlash(names)
}

func extractTMDBCountries(countries []models.TMDBCountry, originCountries []string) string {
	var names []string
	seen := make(map[string]struct{})
	addCountry := func(iso, fallback string) {
		code := strings.ToUpper(strings.TrimSpace(iso))
		label := tmdbCountryNames[code]
		if label == "" {
			label = strings.TrimSpace(fallback)
		}
		if label == "" {
			label = code
		}
		if label == "" {
			return
		}
		if _, ok := seen[label]; ok {
			return
		}
		seen[label] = struct{}{}
		names = append(names, label)
	}

	if len(countries) > 0 {
		for _, c := range countries {
			addCountry(c.ISO31661, c.Name)
		}
	} else {
		for _, code := range originCountries {
			addCountry(code, "")
		}
	}

	return joinStringsWithSlash(names)
}

func extractTMDBGenreNames(genres []models.TMDBGenre) []string {
	raw := make([]string, 0, len(genres))
	for _, g := range genres {
		raw = append(raw, g.Name)
	}
	return filterCandidateTags(0, raw)
}

var (
	tagPureNumberRe = regexp.MustCompile(`^\d+(?:\.\d+)?$`)
	tagRatingRe     = regexp.MustCompile(`^(?:\d+(?:\.\d+)?\s*(?:分|星|/\d+)|[一二三四五]星)$`)
	tagDecadeRe     = regexp.MustCompile(`(?i)^(?:\d{2,4}s|\d{2,4}年代)$`)
	tagDateRe       = regexp.MustCompile(`^(?:\d{2,4}年|\d{2,4}[./-]\d{1,2}(?:[./-]\d{1,2})?)$`)
)

func isNoisyCandidateTag(tag string) bool {
	t := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(tag), "#"))
	if len([]rune(t)) <= 1 {
		return true
	}
	if tagPureNumberRe.MatchString(t) || tagRatingRe.MatchString(t) || tagDecadeRe.MatchString(t) || tagDateRe.MatchString(t) {
		return true
	}
	return false
}

func filterCandidateTags(limit int, groups ...[]string) []string {
	var out []string
	seen := make(map[string]struct{})
	for _, group := range groups {
		for _, raw := range group {
			t := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(raw), "#"))
			if t == "" || isNoisyCandidateTag(t) {
				continue
			}
			key := strings.ToLower(t)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			out = append(out, t)
			if limit > 0 && len(out) >= limit {
				return out
			}
		}
	}
	return out
}

func pickNeoDBLocalized(labels []models.NeoDBLocalizedLabel, prefixes ...string) string {
	for _, prefix := range prefixes {
		for _, l := range labels {
			lang := strings.ToLower(strings.TrimSpace(l.Lang))
			text := strings.TrimSpace(l.Text)
			if text != "" && strings.HasPrefix(lang, prefix) {
				return text
			}
		}
	}
	return ""
}

func derefTrim(s *string) string {
	if s == nil {
		return ""
	}
	return strings.TrimSpace(*s)
}

func cleanStringList(items []string, limit int) []string {
	var out []string
	seen := make(map[string]struct{})
	for _, raw := range items {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}

func getNeoDBData(subjectType, apiTarget, itemUUID string) (models.Subject, string, []string, error) {
	mediaPath := ""
	switch apiTarget {
	case "neodb_book":
		mediaPath = "book"
	case "neodb_movie":
		mediaPath = "movie"
	case "neodb_tv":
		mediaPath = "tv"
	case "neodb_tv_season":
		mediaPath = "tv/season"
	case "neodb_game":
		mediaPath = "game"
	default:
		return models.Subject{}, "", nil, fmt.Errorf("unsupported NeoDB target: %s", apiTarget)
	}

	headers := map[string]string{
		"Accept":          "application/json",
		"Accept-Language": "zh-CN,zh;q=0.9,en;q=0.8",
		"User-Agent":      "Mozilla/5.0",
	}
	if token := strings.TrimSpace(config.App.API.NeoDB); token != "" {
		headers["Authorization"] = "Bearer " + token
	}

	reqURL := fmt.Sprintf("%s/api/%s/%s", strings.TrimRight(NeoDBAPIBaseURL, "/"), mediaPath, itemUUID)
	jsonData, err := requestAPI(reqURL, headers)
	if err != nil {
		return models.Subject{}, "", nil, err
	}

	var item models.NeoDBItemDetail
	if err := json.Unmarshal(jsonData, &item); err != nil {
		return models.Subject{}, "", nil, err
	}

	// 标题优先取中文，缺失时回退 display_title / title / 英文 / 原名
	title := pickNeoDBLocalized(item.LocalizedTitle, "zh-cn", "zh-hans", "zh-hant", "zh-tw", "zh-hk", "zh")
	if title == "" {
		title = strings.TrimSpace(item.DisplayTitle)
	}
	if title == "" {
		title = strings.TrimSpace(item.Title)
	}
	if title == "" {
		title = pickNeoDBLocalized(item.LocalizedTitle, "en")
	}

	altTitle := derefTrim(item.OrigTitle)
	if altTitle == "" || altTitle == title {
		if sub := derefTrim(item.Subtitle); sub != "" && sub != title {
			altTitle = sub
		} else if enTitle := pickNeoDBLocalized(item.LocalizedTitle, "en"); enTitle != "" && enTitle != title {
			altTitle = enTitle
		} else {
			altTitle = ""
		}
	}

	// 简介优先取中文，缺失时回退 description / brief / 英文
	summary := pickNeoDBLocalized(item.LocalizedDescription, "zh-cn", "zh-hans", "zh-hant", "zh-tw", "zh-hk", "zh")
	if summary == "" {
		summary = strings.TrimSpace(item.Description)
	}
	if summary == "" {
		summary = strings.TrimSpace(item.Brief)
	}
	if summary == "" {
		summary = pickNeoDBLocalized(item.LocalizedDescription, "en")
	}

	var creator, press, pubDate, series string
	switch apiTarget {
	case "neodb_book":
		creator = joinStringsWithSlash(cleanStringList(item.Author, 5))
		press = joinStringsWithSlash(cleanStringList(item.Publisher, 3))
		if press == "" {
			press = derefTrim(item.PubHouse)
		}
		pubDate = derefTrim(item.ReleaseDate)
		if pubDate == "" && item.PubYear != nil && *item.PubYear > 0 {
			if item.PubMonth != nil && *item.PubMonth >= 1 && *item.PubMonth <= 12 {
				pubDate = fmt.Sprintf("%04d-%02d", *item.PubYear, *item.PubMonth)
			} else {
				pubDate = strconv.Itoa(*item.PubYear)
			}
		}
		series = derefTrim(item.Series)
	case "neodb_game":
		creator = joinStringsWithSlash(cleanStringList(item.Developer, 5))
		press = joinStringsWithSlash(cleanStringList(item.Publisher, 3))
		pubDate = derefTrim(item.ReleaseDate)
		if pubDate == "" && item.ReleaseYear != nil && *item.ReleaseYear > 0 {
			pubDate = strconv.Itoa(*item.ReleaseYear)
		}
	default: // neodb_movie, neodb_tv, neodb_tv_season
		creator = joinStringsWithSlash(cleanStringList(item.Director, 5))
		if subjectType == "anime" {
			press = joinStringsWithSlash(cleanStringList(item.Producer, 3))
		}
		if press == "" {
			if areas := cleanStringList(item.Area, 5); len(areas) > 0 {
				press = extractTMDBCountries(nil, areas)
			} else if len(item.OriginCountry) > 0 {
				press = extractTMDBCountries(nil, item.OriginCountry)
			}
		}
		pubDate = derefTrim(item.ReleaseDate)
		if pubDate == "" && item.Year != nil && *item.Year > 0 {
			pubDate = strconv.Itoa(*item.Year)
		}
	}

	imageURL := derefTrim(item.CoverImageURL)
	tags := filterCandidateTags(8, item.Genre, item.Tags)

	subject := models.Subject{
		SubjectType: subjectType,
		Title:       title,
		AltTitle:    altTitle,
		Series:      series,
		Creator:     creator,
		Press:       press,
		Summary:     summary,
		PubDate:     pubDate,
		ExternalURL: fmt.Sprintf("https://neodb.social/%s/%s", mediaPath, itemUUID),
	}

	return subject, imageURL, tags, nil
}

func requestAPI(requestURL string, headers map[string]string) ([]byte, error) {
	const maxRetries = 2
	const retryDelay = 2 * time.Second
	client := &http.Client{Timeout: 10 * time.Second}
	var body []byte
	var err error

	for i := 0; i < maxRetries; i++ {
		req, reqErr := http.NewRequest("GET", requestURL, nil)
		if reqErr != nil {
			return nil, reqErr
		}
		for key, value := range headers {
			req.Header.Set(key, value)
		}

		resp, respErr := client.Do(req)
		if respErr != nil {
			err = respErr
			fmt.Printf("Attempt %d: failed to fetch data, error: %v\n", i+1, err)
			time.Sleep(retryDelay)
			continue
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			err = fmt.Errorf("bad status: %s", resp.Status)
			fmt.Printf("Attempt %d: received bad status, error: %v\n", i+1, err)
			time.Sleep(retryDelay)
			continue
		}

		body, err = io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			fmt.Printf("Attempt %d: failed to read response body, error: %v\n", i+1, err)
			time.Sleep(retryDelay)
			continue
		}
		return body, nil
	}
	return nil, fmt.Errorf("failed to fetch data after multiple attempts\n%s", err)
}
