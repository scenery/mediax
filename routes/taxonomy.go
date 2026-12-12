package routes

import (
	"fmt"
	"html/template"
	"math"
	"net/http"
	"net/url"
	"strings"

	"github.com/scenery/mediax/config"
	"github.com/scenery/mediax/handlers"
	"github.com/scenery/mediax/helpers"
	"github.com/scenery/mediax/models"
)

func handleSeries(w http.ResponseWriter, r *http.Request) {
	handleTaxonomy(w, r, "series")
}

func handleTag(w http.ResponseWriter, r *http.Request) {
	handleTaxonomy(w, r, "tag")
}

func handleRenameSeries(w http.ResponseWriter, r *http.Request) {
	handleRenameTaxonomy(w, r, "series")
}

func handleRenameTag(w http.ResponseWriter, r *http.Request) {
	handleRenameTaxonomy(w, r, "tag")
}

func handleRenameTaxonomy(w http.ResponseWriter, r *http.Request, kind string) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}

	if err := r.ParseForm(); err != nil {
		handleError(w, fmt.Sprintf("failed to parse form: %v", err), kind, http.StatusBadRequest)
		return
	}

	oldName := strings.TrimSpace(r.FormValue("old_name"))
	rawNewName := r.FormValue("new_name")

	newName, err := handlers.NormalizeTaxonomyRename(kind, rawNewName)
	if err != nil {
		handleError(w, err.Error(), kind, http.StatusBadRequest)
		return
	}

	if _, err := handlers.RenameTaxonomy(kind, oldName, newName); err != nil {
		handleError(w, fmt.Sprintf("failed to rename %s: %v", kind, err), kind, http.StatusInternalServerError)
		return
	}

	target := helpers.WithBaseURL(fmt.Sprintf("/%s?name=%s", kind, url.QueryEscape(newName)))
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func handleTaxonomy(w http.ResponseWriter, r *http.Request, kind string) {
	kindLabel := helpers.GetSubjectTypeName(kind)
	name := strings.TrimSpace(r.URL.Query().Get("name"))

	if name == "" {
		items, err := handlers.GetTaxonomyCounts(kind)
		if err != nil {
			handleError(w, fmt.Sprintf("failed to get %s list: %v", kind, err), "home", 500)
			return
		}
		data := models.TaxonomyIndexView{
			Header:     helpers.GetHeader(kind),
			PageTitle:  "全部" + kindLabel,
			Kind:       kind,
			KindLabel:  kindLabel,
			TotalCount: len(items),
			Items:      items,
		}
		renderPage(w, "taxonomy_index.html", data)
		return
	}

	validTypes := map[string]bool{
		"all":   true,
		"book":  true,
		"movie": true,
		"tv":    true,
		"anime": true,
		"game":  true,
	}
	subjectType := r.URL.Query().Get("subject_type")
	if subjectType == "" {
		subjectType = "all"
	} else if !validTypes[subjectType] {
		handleError(w, "Invalid subject type", "home", 400)
		return
	}

	sortBy, err := helpers.StringToInt(r.URL.Query().Get("sort_by"))
	if err != nil || sortBy < 1 || sortBy > 4 {
		sortBy = 1
	}

	pageSize := config.App.Pagination.PageSize
	page, err := helpers.StringToInt(r.URL.Query().Get("page"))
	if err != nil || page < 1 {
		page = 1
	}

	subjects, typeCounts, err := handlers.GetSubjectsByTaxonomy(kind, name, subjectType, sortBy)
	if err != nil {
		handleError(w, fmt.Sprintf("failed to get %s subjects: %v", kind, err), "home", 500)
		return
	}

	total := len(subjects)
	totalPages := int(math.Ceil(float64(total) / float64(pageSize)))
	if totalPages > 0 && page > totalPages {
		page = 1
	}

	start := (page - 1) * pageSize
	end := start + pageSize
	if start > total {
		start = total
	}
	if end > total {
		end = total
	}
	pagedSubjects := subjects[start:end]

	var filterCounts []models.TaxonomyCount
	for _, cat := range helpers.GetCategories() {
		if c := typeCounts[cat]; c > 0 {
			filterCounts = append(filterCounts, models.TaxonomyCount{
				Name:  cat,
				Count: c,
			})
		}
	}
	allCount := 0
	for _, c := range typeCounts {
		allCount += c
	}

	pageParams := fmt.Sprintf("&name=%s", url.QueryEscape(name))
	if subjectType != "all" {
		pageParams += fmt.Sprintf("&subject_type=%s", subjectType)
	}
	if sortBy != 1 {
		pageParams += fmt.Sprintf("&sort_by=%d", sortBy)
	}

	pageTitle := fmt.Sprintf("%s: %s", kindLabel, name)
	if kind == "tag" {
		pageTitle = "#" + name
	}

	data := models.TaxonomyListView{
		Header:       helpers.GetHeader(kind),
		PageTitle:    pageTitle,
		Kind:         kind,
		KindLabel:    kindLabel,
		Name:         name,
		SubjectType:  subjectType,
		TotalCount:   allCount,
		FilterCounts: filterCounts,
		SortBy:       sortBy,
		CurrentPage:  page,
		TotalPages:   totalPages,
		PageNumbers:  generatePageNumbers(page, totalPages),
		PageParams:   template.URL(pageParams),
		Subjects:     processCategoryHTML(pagedSubjects),
	}

	renderPage(w, "taxonomy.html", data)
}
