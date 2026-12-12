package routes

import (
	"fmt"
	"log"
	"net/http"
	"strings"

	"github.com/scenery/mediax/dataops"
	"github.com/scenery/mediax/handlers"
	"github.com/scenery/mediax/helpers"

	"github.com/google/uuid"
)

func handleSubject(w http.ResponseWriter, r *http.Request) {
	var err error
	pathParts := strings.Split(r.URL.Path[1:], "/")
	subjectType := pathParts[0]
	uuidStr := pathParts[1]
	if uuidStr == "" {
		http.Redirect(w, r, helpers.WithBaseURL("/"+subjectType), http.StatusSeeOther)
		return
	} else {
		_, err = uuid.Parse(uuidStr)
		if err != nil {
			http.NotFound(w, r)
			return
		}
	}

	if len(pathParts) == 2 {
		handleViewSubject(w, uuidStr)
		return
	} else if len(pathParts) == 3 {
		switch pathParts[2] {
		case "edit":
			handleEditSubject(w, r, uuidStr)
			return
		case "refresh":
			handleRefreshSubject(w, r, uuidStr)
			return
		case "delete":
			handleDeleteSubject(w, r, subjectType, uuidStr)
			return
		default:
			handleError(w, "404 page not found", "home", 404)
			return
		}
	} else {
		handleError(w, "404 page not found", "home", 404)
		return
	}
}

func handleViewSubject(w http.ResponseWriter, uuidStr string) {
	subject, err := handlers.GetSubject(uuidStr)
	if err != nil {
		handleError(w, fmt.Sprint(err), "home", 404)
		return
	}

	data := processSingleHTML(subject.Title, 1, subject)
	renderPage(w, "single.html", data)
}

func handleEditSubject(w http.ResponseWriter, r *http.Request, uuidStr string) {
	switch r.Method {
	case http.MethodGet:
		subject, err := handlers.GetSubject(uuidStr)
		if err != nil {
			handleError(w, fmt.Sprint(err), "home", 500)
			return
		}
		data := processManageHTML("编辑 "+subject.Title, 2, subject)
		renderPage(w, "manage.html", data)
		return
	case http.MethodPost:
		subjectURL, err := handlers.ManageSubject(w, r, uuidStr)
		if err != nil {
			handleError(w, fmt.Sprint(err), "home", 500)
			return
		}
		http.Redirect(w, r, subjectURL, http.StatusSeeOther)
		return
	default:
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}
}

func handleRefreshSubject(w http.ResponseWriter, r *http.Request, uuidStr string) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}

	subject, err := handlers.GetSubject(uuidStr)
	if err != nil {
		handleError(w, fmt.Sprint(err), "home", 404)
		return
	}

	origSubjectType := subject.SubjectType
	origExternalURL := strings.TrimSpace(subject.ExternalURL)

	// 保留表单中用户已编辑但尚未提交的内容
	if err := r.ParseMultipartForm(10 << 20); err == nil {
		if v := strings.TrimSpace(r.FormValue("title")); v != "" {
			subject.Title = v
		}
		if _, exists := r.Form["alt_title"]; exists {
			subject.AltTitle = strings.TrimSpace(r.FormValue("alt_title"))
		}
		if _, exists := r.Form["series"]; exists {
			subject.Series = strings.TrimSpace(r.FormValue("series"))
		}
		if _, exists := r.Form["tag_input"]; exists || len(r.Form["tag_selected"]) > 0 {
			subject.Tag = helpers.MergeTaxonomyValues(r.Form["tag_selected"], r.FormValue("tag_input"), true)
		}
		if _, exists := r.Form["creator"]; exists {
			subject.Creator = strings.TrimSpace(r.FormValue("creator"))
		}
		if _, exists := r.Form["press"]; exists {
			subject.Press = strings.TrimSpace(r.FormValue("press"))
		}
		if _, exists := r.Form["pub_date"]; exists {
			subject.PubDate = strings.TrimSpace(r.FormValue("pub_date"))
		}
		if v := strings.TrimSpace(r.FormValue("mark_date")); v != "" {
			subject.MarkDate = v
		}
		if _, exists := r.Form["summary"]; exists {
			subject.Summary = r.FormValue("summary")
		}
		if _, exists := r.Form["comment"]; exists {
			subject.Comment = r.FormValue("comment")
		}
		if st := strings.TrimSpace(r.FormValue("subject_type")); st != "" {
			if valid, _ := handlers.ValidateSubjectType(st); valid {
				subject.SubjectType = st
			}
		}
		if statusStr := strings.TrimSpace(r.FormValue("status")); statusStr != "" {
			if statusVal, err := helpers.StringToInt(statusStr); err == nil && statusVal >= 1 && statusVal <= 5 {
				subject.Status = statusVal
			}
		}
		if ratingStr := strings.TrimSpace(r.FormValue("rating")); ratingStr != "" {
			if ratingVal, err := helpers.StringToInt(ratingStr); err == nil && ratingVal >= 0 && ratingVal <= 10 {
				subject.Rating = ratingVal
			}
		}
	}
	subject.ExternalURL = origExternalURL

	refreshNotice := ""
	refreshError := false
	var metaTags []string

	fetchType := subject.SubjectType
	subjectID, apiTarget, err := processExternalURL(origExternalURL, fetchType)
	if err != nil && fetchType != origSubjectType {
		fetchType = origSubjectType
		subjectID, apiTarget, err = processExternalURL(origExternalURL, fetchType)
	}

	if err != nil {
		log.Printf("Refresh skipped for %s: %v", uuidStr, err)
		refreshNotice = "外部链接不支持自动刷新，已保留原内容"
		refreshError = true
	} else {
		fetched, _, fetchedMetaTags, fetchErr := dataops.FetchMediaMetadata(fetchType, subjectID, apiTarget)
		if fetchErr != nil {
			log.Printf("Failed to refresh metadata for %s (%s): %v", uuidStr, origExternalURL, fetchErr)
			refreshNotice = "获取最新信息失败，已保留原内容"
			refreshError = true
		} else {
			metaTags = fetchedMetaTags
			if fetched.Title != "" {
				subject.Title = fetched.Title
			}
			if fetched.AltTitle != "" {
				subject.AltTitle = fetched.AltTitle
			}
			if fetched.Creator != "" {
				subject.Creator = fetched.Creator
			}
			if fetched.Press != "" {
				subject.Press = fetched.Press
			}
			if fetched.Summary != "" {
				subject.Summary = fetched.Summary
			}
			refreshNotice = "已获取最新信息，请确认后点击「提交修改」保存"
		}
	}

	data := processManageHTML("编辑 "+subject.Title, 2, subject, metaTags...)
	data.ImageURL = helpers.WithBaseURL(getImageURL(2, subject.HasImage, origSubjectType, subject.UUID, subject.ExternalURL))
	data.SubmitURL = helpers.WithBaseURL(fmt.Sprintf("/%s/%s/edit", origSubjectType, subject.UUID))
	data.CancelURL = helpers.WithBaseURL(fmt.Sprintf("/%s/%s", origSubjectType, subject.UUID))
	if data.RefreshURL == "" {
		if _, _, checkErr := processExternalURL(origExternalURL, origSubjectType); checkErr == nil {
			data.RefreshURL = helpers.WithBaseURL(fmt.Sprintf("/%s/%s/refresh", origSubjectType, subject.UUID))
		}
	}
	data.RefreshNotice = refreshNotice
	data.RefreshError = refreshError

	renderPage(w, "manage.html", data)
}

func handleDeleteSubject(w http.ResponseWriter, r *http.Request, subjectType, uuidStr string) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}

	err := r.ParseForm()
	if err != nil {
		handleError(w, fmt.Sprint(err), "home", 500)
		return
	}
	deleteConfirm := r.FormValue("confirm_delete")
	if deleteConfirm != "purge-it" {
		http.Redirect(w, r, helpers.WithBaseURL(fmt.Sprintf("/%s/%s", subjectType, uuidStr)), http.StatusSeeOther)
		return
	}
	err = handlers.ManageDelSubject(uuidStr, subjectType)
	if err != nil {
		handleError(w, fmt.Sprint(err), "home", 500)
		return
	}
	http.Redirect(w, r, helpers.WithBaseURL("/"+subjectType), http.StatusSeeOther)
}
