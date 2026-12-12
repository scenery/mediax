package dataops

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/scenery/mediax/models"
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

	candidateTags := make([]string, 0, len(bangumiSubject.MetaTags)+5)
	candidateTags = append(candidateTags, bangumiSubject.MetaTags...)
	for i, tag := range bangumiSubject.Tags {
		if i >= 5 {
			break
		}
		candidateTags = append(candidateTags, tag.Name)
	}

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
