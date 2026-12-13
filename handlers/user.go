package handlers

import (
	"fmt"
	"math"
	"math/rand/v2"
	"sort"
	"strings"
	"time"

	"github.com/scenery/mediax/cache"
	"github.com/scenery/mediax/config"
	"github.com/scenery/mediax/database"
	"github.com/scenery/mediax/helpers"
	"github.com/scenery/mediax/models"
)

type userSubjectRow struct {
	UUID        string
	SubjectType string
	Title       string
	Series      string
	Tag         string
	Status      int
	Rating      int
	HasImage    int
	MarkDate    string
}

func getUserRowsByCategory(subjectType string) ([]userSubjectRow, error) {
	cacheKey := fmt.Sprintf("user_rows:%s", subjectType)
	if cached, found := cache.GetCache(cacheKey); found {
		return cached.([]userSubjectRow), nil
	}

	db := database.GetDB()
	var catRows []userSubjectRow
	err := db.Table("subject").
		Select("uuid, subject_type, title, series, tag, status, rating, has_image, mark_date").
		Where("subject_type = ?", subjectType).
		Order("mark_date DESC, id DESC").
		Find(&catRows).Error
	if err != nil {
		return nil, err
	}

	cache.SetCache(cacheKey, catRows)
	return catRows, nil
}

func GetUserDashboard(selectedYear string) (models.UserView, error) {
	enabledCats := helpers.GetCategories()
	var rows []userSubjectRow
	for _, cat := range enabledCats {
		catRows, err := getUserRowsByCategory(cat)
		if err != nil {
			return models.UserView{}, err
		}
		rows = append(rows, catRows...)
	}

	// 1. 收集年份列表 & 进行中条目
	yearSet := make(map[string]bool)
	var doingItems []models.UserDoingItem
	var sinceYear string

	for _, r := range rows {
		year := extractYear(r.MarkDate)
		if year != "" && r.Status == 3 {
			yearSet[year] = true
			if sinceYear == "" || year < sinceYear {
				sinceYear = year
			}
		}

		if r.Status == 2 {
			_, actionShort := helpers.GetSubjectActionName(r.SubjectType)
			imgURL := "/static/default-cover.jpg"
			if r.HasImage == 1 {
				imgURL = fmt.Sprintf("/%s/%s/%s.jpg", config.ThumbnailDir, r.SubjectType, r.UUID)
			}
			doingItems = append(doingItems, models.UserDoingItem{
				SubjectType:     r.SubjectType,
				SubjectTypeName: helpers.GetSubjectTypeName(r.SubjectType),
				StatusText:      fmt.Sprintf("在%s", actionShort),
				Title:           r.Title,
				MarkDate:        r.MarkDate,
				SubjectURL:      helpers.WithBaseURL(fmt.Sprintf("/%s/%s", r.SubjectType, r.UUID)),
				ImageURL:        helpers.WithBaseURL(imgURL),
			})
		}
	}

	availableYears := make([]string, 0, len(yearSet))
	for y := range yearSet {
		availableYears = append(availableYears, y)
	}
	sort.Slice(availableYears, func(i, j int) bool {
		return availableYears[i] > availableYears[j]
	})

	// 默认年份：如果未指定，优先选当前年份（有记录则用当前年，否则用最近有记录年份，全空则 all）
	if selectedYear == "" {
		currentYear := fmt.Sprintf("%d", time.Now().Year())
		if yearSet[currentYear] {
			selectedYear = currentYear
		} else if len(availableYears) > 0 {
			selectedYear = availableYears[0]
		} else {
			selectedYear = "all"
		}
	} else if selectedYear != "all" && !yearSet[selectedYear] {
		selectedYear = "all"
	}

	// 2. 按选定年份统计已完成（status == 3）的条目
	catCounts := make(map[string]int, len(enabledCats))
	tagCounts := make(map[string]int)
	seriesCounts := make(map[string]int)
	monthCounts := make([]int, 12)
	yearCounts := make(map[string]int)
	bucketCounts := make([]int, 5) // [9-10, 7-8, 5-6, 3-4, 1-2]

	doneCount := 0
	ratedCount := 0
	ratingSum := 0
	highRatedCount := 0
	allTotalCount := 0

	var topCandidates []userSubjectRow

	for _, r := range rows {
		allTotalCount++

		if r.Status != 3 {
			continue
		}
		year := extractYear(r.MarkDate)
		if year != "" {
			yearCounts[year]++
		}

		if selectedYear != "all" && year != selectedYear {
			continue
		}

		doneCount++
		catCounts[r.SubjectType]++

		if r.Rating > 0 {
			ratedCount++
			ratingSum += r.Rating
			if r.Rating >= 8 {
				highRatedCount++
			}
			switch {
			case r.Rating >= 9:
				bucketCounts[0]++
			case r.Rating >= 7:
				bucketCounts[1]++
			case r.Rating >= 5:
				bucketCounts[2]++
			case r.Rating >= 3:
				bucketCounts[3]++
			default:
				bucketCounts[4]++
			}
			topCandidates = append(topCandidates, r)
		}

		if selectedYear != "all" {
			if m := extractMonth(r.MarkDate); m >= 1 && m <= 12 {
				monthCounts[m-1]++
			}
		}

		if s := strings.TrimSpace(r.Series); s != "" {
			seriesCounts[s]++
		}
		for _, t := range helpers.SplitTaxonomy(r.Tag) {
			tagCounts[t]++
		}
	}

	avgRating := "—"
	if ratedCount > 0 {
		avgRating = fmt.Sprintf("%.1f", float64(ratingSum)/float64(ratedCount))
	}
	highRatedPct := 0
	if ratedCount > 0 {
		highRatedPct = int(math.Round(float64(highRatedCount) * 100 / float64(ratedCount)))
	}

	// 3. 分类分布 & 最爱分类
	maxCat := 0
	for _, c := range enabledCats {
		if catCounts[c] > maxCat {
			maxCat = catCounts[c]
		}
	}
	categoryStats := make([]models.UserCategoryStat, 0, len(enabledCats))
	var favoriteCat models.UserCategoryStat
	for _, c := range enabledCats {
		cnt := catCounts[c]
		pct := 0
		if doneCount > 0 {
			pct = int(math.Round(float64(cnt) * 100 / float64(doneCount)))
		}
		barW := 0
		if maxCat > 0 && cnt > 0 {
			barW = int(math.Round(float64(cnt) * 100 / float64(maxCat)))
			if barW < 4 {
				barW = 4
			}
		}
		st := models.UserCategoryStat{
			SubjectType: c,
			Name:        helpers.GetSubjectTypeName(c),
			Unit:        helpers.GetSubjectUnitName(c),
			Count:       cnt,
			Percent:     pct,
			BarWidth:    barW,
		}
		categoryStats = append(categoryStats, st)
		if cnt > favoriteCat.Count {
			favoriteCat = st
		}
	}

	// 4. 评分分布（5 档）
	bucketLabels := []struct {
		label string
		stars string
	}{
		{"9–10 分", "★★★★★"},
		{"7–8 分", "★★★★☆"},
		{"5–6 分", "★★★☆☆"},
		{"3–4 分", "★★☆☆☆"},
		{"1–2 分", "★☆☆☆☆"},
	}
	maxBucket := 0
	for _, c := range bucketCounts {
		if c > maxBucket {
			maxBucket = c
		}
	}
	ratingBuckets := make([]models.UserRatingBucket, 0, 5)
	for i, meta := range bucketLabels {
		cnt := bucketCounts[i]
		barW := 0
		if maxBucket > 0 && cnt > 0 {
			barW = int(math.Round(float64(cnt) * 100 / float64(maxBucket)))
			if barW < 4 {
				barW = 4
			}
		}
		ratingBuckets = append(ratingBuckets, models.UserRatingBucket{
			Label:    meta.label,
			Stars:    meta.stars,
			Count:    cnt,
			BarWidth: barW,
		})
	}

	// 5. 柱状图（年度按 12 月，全部按历年）
	chartTitle, chartSubtitle, chartWidth, chartBars := buildUserChart(selectedYear, monthCounts, yearCounts, availableYears, doneCount)

	// 6. 高频标签 & 系列
	topTags := topTaxonomyCounts(tagCounts, 12)
	topSeries := topTaxonomyCounts(seriesCounts, 8)

	// 7. 高分精选墙（从 10 分依次向下补位至 6 个；同分数档超出剩余名额时随机抽取，每次刷新不同）
	const limitTop = 6
	byRating := make(map[int][]userSubjectRow)
	for _, r := range topCandidates {
		byRating[r.Rating] = append(byRating[r.Rating], r)
	}
	pickedTop := make([]userSubjectRow, 0, limitTop)
	for rating := 10; rating >= 1 && len(pickedTop) < limitTop; rating-- {
		group := byRating[rating]
		if len(group) == 0 {
			continue
		}
		need := limitTop - len(pickedTop)
		if len(group) > need {
			rand.Shuffle(len(group), func(i, j int) {
				group[i], group[j] = group[j], group[i]
			})
			pickedTop = append(pickedTop, group[:need]...)
		} else {
			pickedTop = append(pickedTop, group...)
		}
	}
	topRatedItems := make([]models.UserTopItem, 0, len(pickedTop))
	for _, r := range pickedTop {
		imgURL := "/static/default-cover.jpg"
		if r.HasImage == 1 {
			imgURL = fmt.Sprintf("/%s/%s/%s.jpg", config.ThumbnailDir, r.SubjectType, r.UUID)
		}
		topRatedItems = append(topRatedItems, models.UserTopItem{
			Title:           r.Title,
			SubjectType:     r.SubjectType,
			SubjectTypeName: helpers.GetSubjectTypeName(r.SubjectType),
			Rating:          r.Rating,
			MarkDate:        r.MarkDate,
			SubjectURL:      helpers.WithBaseURL(fmt.Sprintf("/%s/%s", r.SubjectType, r.UUID)),
			ImageURL:        helpers.WithBaseURL(imgURL),
		})
	}

	// 拆分进行中条目：先随机打乱，优先每分类随机选 1 条；总数 >= 4 时随机补位至 4 条，总数为 3 时显示 2 条
	targetPreview := len(doingItems)
	switch {
	case targetPreview >= 4:
		targetPreview = 4
	case targetPreview == 3:
		targetPreview = 2
	}

	shuffledDoing := append([]models.UserDoingItem{}, doingItems...)
	rand.Shuffle(len(shuffledDoing), func(i, j int) {
		shuffledDoing[i], shuffledDoing[j] = shuffledDoing[j], shuffledDoing[i]
	})

	picked := make([]bool, len(shuffledDoing))
	seenDoingCat := make(map[string]bool)
	var doingPreview, doingMore []models.UserDoingItem

	for i, item := range shuffledDoing {
		if len(doingPreview) >= targetPreview {
			break
		}
		if !seenDoingCat[item.SubjectType] {
			seenDoingCat[item.SubjectType] = true
			picked[i] = true
			doingPreview = append(doingPreview, item)
		}
	}
	for i, item := range shuffledDoing {
		if len(doingPreview) >= targetPreview {
			break
		}
		if !picked[i] {
			picked[i] = true
			doingPreview = append(doingPreview, item)
		}
	}
	for i, item := range shuffledDoing {
		if !picked[i] {
			doingMore = append(doingMore, item)
		}
	}
	sort.SliceStable(doingMore, func(i, j int) bool {
		return doingMore[i].MarkDate > doingMore[j].MarkDate
	})

	pageTitle := "个人档案"
	if selectedYear != "all" {
		pageTitle = selectedYear + " 年度回顾"
	}

	return models.UserView{
		Header:         helpers.GetHeader("user"),
		PageTitle:      pageTitle,
		SelectedYear:   selectedYear,
		AvailableYears: availableYears,
		SinceYear:      sinceYear,
		AllTotalCount:  allTotalCount,
		DoingTotal:     len(doingItems),
		DoingPreview:   doingPreview,
		DoingMore:      doingMore,
		DoneCount:      doneCount,
		RatedCount:     ratedCount,
		AvgRating:      avgRating,
		HighRatedCount: highRatedCount,
		HighRatedPct:   highRatedPct,
		FavoriteCat:    favoriteCat,
		ChartTitle:     chartTitle,
		ChartSubtitle:  chartSubtitle,
		ChartWidth:     chartWidth,
		ChartBars:      chartBars,
		CategoryStats:  categoryStats,
		RatingBuckets:  ratingBuckets,
		TopTags:        topTags,
		TopSeries:      topSeries,
		TopRatedItems:  topRatedItems,
	}, nil
}

func buildUserChart(selectedYear string, monthCounts []int, yearCounts map[string]int, availableYears []string, doneCount int) (string, string, int, []models.UserChartBar) {
	const (
		plotTop    = 20
		plotHeight = 76
		barWidth   = 22
	)

	type rawBar struct {
		label    string
		linkYear string
		count    int
	}

	var items []rawBar
	var title, subtitle string

	if selectedYear != "all" {
		title = selectedYear + " 月度节奏"
		peakMonth := 0
		peakVal := 0
		for m := 0; m < 12; m++ {
			c := monthCounts[m]
			items = append(items, rawBar{
				label: fmt.Sprintf("%d月", m+1),
				count: c,
			})
			if c > peakVal {
				peakVal = c
				peakMonth = m + 1
			}
		}
		if peakVal > 0 {
			subtitle = fmt.Sprintf("峰值 %d 月（%d 部） · 月均 %.1f", peakMonth, peakVal, float64(doneCount)/12.0)
		} else {
			subtitle = "本年暂无已完成记录"
		}
	} else {
		title = "历年完成趋势"
		// 取最近 10 年，按时间正序排列
		years := append([]string{}, availableYears...)
		if len(years) > 10 {
			years = years[:10]
		}
		sort.Strings(years)
		peakYear := ""
		peakVal := 0
		for _, y := range years {
			c := yearCounts[y]
			items = append(items, rawBar{
				label:    y,
				linkYear: y,
				count:    c,
			})
			if c > peakVal {
				peakVal = c
				peakYear = y
			}
		}
		if peakVal > 0 {
			subtitle = fmt.Sprintf("最高产年份 %s（%d 部） · 共跨越 %d 年", peakYear, peakVal, len(availableYears))
		} else {
			subtitle = "暂无已完成记录"
		}
	}

	if len(items) == 0 {
		return title, subtitle, 480, nil
	}

	maxVal := 0
	for _, it := range items {
		if it.count > maxVal {
			maxVal = it.count
		}
	}

	chartWidth := 600
	step := chartWidth / len(items)
	bars := make([]models.UserChartBar, 0, len(items))

	for i, it := range items {
		centerX := i*step + step/2
		x := centerX - barWidth/2
		barH := 0
		if maxVal > 0 && it.count > 0 {
			barH = int(math.Round(float64(it.count) * float64(plotHeight) / float64(maxVal)))
			if barH < 8 {
				barH = 8
			}
		}
		barY := plotTop + plotHeight - barH
		bars = append(bars, models.UserChartBar{
			Label:    it.label,
			LinkYear: it.linkYear,
			Count:    it.count,
			X:        x,
			BarY:     barY,
			BarH:     barH,
			LabelX:   centerX,
			TextY:    barY - 6,
			IsPeak:   maxVal > 0 && it.count == maxVal,
		})
	}

	return title, subtitle, chartWidth, bars
}

func topTaxonomyCounts(counts map[string]int, limit int) []models.TaxonomyCount {
	items := make([]models.TaxonomyCount, 0, len(counts))
	for name, cnt := range counts {
		items = append(items, models.TaxonomyCount{Name: name, Count: cnt})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Count != items[j].Count {
			return items[i].Count > items[j].Count
		}
		return items[i].Name < items[j].Name
	})
	if len(items) > limit {
		items = items[:limit]
	}
	return items
}

func extractYear(markDate string) string {
	s := strings.TrimSpace(markDate)
	if len(s) < 4 {
		return ""
	}
	y := s[:4]
	for _, ch := range y {
		if ch < '0' || ch > '9' {
			return ""
		}
	}
	return y
}

func extractMonth(markDate string) int {
	t, err := time.Parse("2006-01-02", strings.TrimSpace(markDate))
	if err != nil {
		return 0
	}
	return int(t.Month())
}
