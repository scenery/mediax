package handlers

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/scenery/mediax/cache"
	"github.com/scenery/mediax/database"
	"github.com/scenery/mediax/helpers"
	"github.com/scenery/mediax/models"
	"gorm.io/gorm"
)

const (
	maxRecTags  = 8
	minRecScore = 45
)

type taxonomyRow struct {
	UUID     string
	Title    string
	AltTitle string
	Series   string
	Tag      string
}

type titleForm struct {
	Full   []rune
	Prefix []rune
}

type taxonomyRecord struct {
	UUID       string
	TitleForms []titleForm
	Series     string
	TagList    []string
}

type taxonomyIndex struct {
	Records      []taxonomyRecord
	SeriesCounts map[string]int
	TagCounts    map[string]int
}

var (
	titleNoiseBracketRe = regexp.MustCompile(`(?i)[（(\[【][^）)\]】]*(?:第[一二三四五六七八九十百0-9]+[季部卷集话期篇]|season|part|vol|剧场版|总集篇|前篇|后篇|上篇|下篇|最终|完结|特别篇|番外|ova|oad|sp|special|remake|重制)[^）)\]】]*[）)\]】]`)
	titleNoiseWordRe    = regexp.MustCompile(`(?i)(第\s*[一二三四五六七八九十百0-9]+\s*[季部卷集话期篇]|season\s*[0-9]+|s[0-9]+|part\s*[0-9]+|cour\s*[0-9]+|vol\.?\s*[0-9]+|剧场版|总集篇|前篇|后篇|上篇|下篇|最终季|完结篇|特别篇|番外篇|ova|oad|special|remake|重制版)`)
	titleTrailingNumRe  = regexp.MustCompile(`(?i)(?:\s*[-~·]?\s*(?:[0-9]+|[ivx]+))$`)

	// 从带季数/部数/续集编号的标题中推断系列名
	seriesExplicitMarkerRe = regexp.MustCompile(`(?i)(?:第\s*[0-9一二三四五六七八九十百]+\s*[季部期卷篇辑]|最终季|完结篇|(?:[\s:：\-—·（(\[【]+|^)(?:season\s*\d+|\d+(?:st|nd|rd|th)\s+season|s\d{1,2}(?:\b|$)|part\s*(?:\d+|one|two|three|four|five|ii|iii|iv|v)\b|\d+期))`)
	seriesTrailingSeqRe    = regexp.MustCompile(`(?i)(?:[\s:：\-—·]+(?:[2-9]|1[0-5]|II|III|IV|VI|VII|VIII|IX)|(?:[^\x00-\x7F])[2-9])$`)
)

func getTaxonomyIndex() (*taxonomyIndex, error) {
	if cached, found := cache.GetCache("taxonomy:index"); found {
		return cached.(*taxonomyIndex), nil
	}

	db := database.GetDB()
	var rows []taxonomyRow
	err := db.Table("subject").
		Select("uuid, title, alt_title, series, tag").
		Where("series != '' OR tag != ''").
		Find(&rows).Error
	if err != nil {
		return nil, err
	}

	idx := &taxonomyIndex{
		Records:      make([]taxonomyRecord, 0, len(rows)),
		SeriesCounts: make(map[string]int),
		TagCounts:    make(map[string]int),
	}

	for _, row := range rows {
		series := strings.TrimSpace(row.Series)
		tagList := helpers.SplitTaxonomy(row.Tag)
		if series == "" && len(tagList) == 0 {
			continue
		}

		if series != "" {
			idx.SeriesCounts[series]++
		}
		for _, t := range tagList {
			idx.TagCounts[t]++
		}

		idx.Records = append(idx.Records, taxonomyRecord{
			UUID:       row.UUID,
			TitleForms: extractTitleForms(row.Title, row.AltTitle),
			Series:     series,
			TagList:    tagList,
		})
	}

	cache.SetCache("taxonomy:index", idx)
	return idx, nil
}

func GetTaxonomyCounts(kind string) ([]models.TaxonomyCount, error) {
	idx, err := getTaxonomyIndex()
	if err != nil {
		return nil, err
	}

	var countMap map[string]int
	if kind == "series" {
		countMap = idx.SeriesCounts
	} else {
		countMap = idx.TagCounts
	}

	items := make([]models.TaxonomyCount, 0, len(countMap))
	for name, count := range countMap {
		items = append(items, models.TaxonomyCount{
			Name:  name,
			Count: count,
		})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Count != items[j].Count {
			return items[i].Count > items[j].Count
		}
		return items[i].Name < items[j].Name
	})
	return items, nil
}

func GetSubjectsByTaxonomy(kind, name, subjectType string, sortBy int) ([]models.SubjectSummary, map[string]int, error) {
	db := database.GetDB()
	var query = db.Table("subject")
	if kind == "series" {
		query = query.Where("series = ?", name)
	} else {
		query = query.Where("tag != '' AND INSTR(';' || tag || ';', ';' || ? || ';') > 0", name)
	}

	switch sortBy {
	case 2:
		query = query.Order("mark_date DESC")
	case 3:
		query = query.Order("id ASC")
	case 4:
		query = query.Order("mark_date ASC")
	case 5:
		query = query.Order("rating DESC, mark_date DESC, id DESC")
	case 6:
		query = query.Order("CASE WHEN rating = 0 THEN 1 ELSE 0 END ASC, rating ASC, mark_date DESC, id DESC")
	default:
		query = query.Order("id DESC")
	}

	var allMatched []models.SubjectSummary
	if err := query.Find(&allMatched).Error; err != nil {
		return nil, nil, err
	}

	typeCounts := make(map[string]int)
	var filtered []models.SubjectSummary
	for _, s := range allMatched {
		typeCounts[s.SubjectType]++
		if subjectType == "all" || s.SubjectType == subjectType {
			filtered = append(filtered, s)
		}
	}

	return filtered, typeCounts, nil
}

func NormalizeTaxonomyRename(kind, raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if kind == "tag" {
		name = strings.TrimSpace(strings.TrimLeft(name, "#"))
	}
	if name == "" {
		return "", errors.New("new name cannot be empty")
	}
	if strings.ContainsAny(name, ";；") {
		return "", errors.New("name cannot contain semicolon (;)")
	}
	if len(name) > 128 {
		return "", errors.New("name is too long")
	}
	return name, nil
}

func RenameTaxonomy(kind, oldName, newName string) (int, error) {
	oldName = strings.TrimSpace(oldName)
	if oldName == "" {
		return 0, errors.New("original name cannot be empty")
	}
	cleanNew, err := NormalizeTaxonomyRename(kind, newName)
	if err != nil {
		return 0, err
	}
	if oldName == cleanNew {
		return 0, nil
	}

	type affectedRow struct {
		UUID        string
		SubjectType string
		Tag         string
	}

	db := database.GetDB()
	var affected []affectedRow

	err = db.Transaction(func(tx *gorm.DB) error {
		if kind == "series" {
			if err := tx.Table("subject").
				Select("uuid, subject_type").
				Where("series = ?", oldName).
				Find(&affected).Error; err != nil {
				return err
			}
			if len(affected) == 0 {
				return nil
			}
			return tx.Table("subject").
				Where("series = ?", oldName).
				Update("series", cleanNew).Error
		}

		if err := tx.Table("subject").
			Select("uuid, subject_type, tag").
			Where("tag != '' AND INSTR(';' || tag || ';', ';' || ? || ';') > 0", oldName).
			Find(&affected).Error; err != nil {
			return err
		}
		for _, row := range affected {
			tags := helpers.SplitTaxonomy(row.Tag)
			updated := make([]string, 0, len(tags))
			seen := make(map[string]struct{}, len(tags))
			for _, t := range tags {
				if t == oldName {
					t = cleanNew
				}
				if _, ok := seen[t]; ok {
					continue
				}
				seen[t] = struct{}{}
				updated = append(updated, t)
			}
			merged := strings.Join(updated, ";")
			if merged != row.Tag {
				if err := tx.Table("subject").
					Where("uuid = ?", row.UUID).
					Update("tag", merged).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}

	if len(affected) > 0 {
		typesToClear := make(map[string]struct{})
		for _, row := range affected {
			cache.DeleteCache(fmt.Sprintf("subject:%s", row.UUID))
			typesToClear[row.SubjectType] = struct{}{}
		}
		for subjectType := range typesToClear {
			cache.ClearPageCache(subjectType)
			cache.ClearUserRowsCache(subjectType)
		}
		cache.ClearTaxonomyCache()
		cache.ClearSearchCache()
	}

	return len(affected), nil
}

func BuildTaxonomyFields(subject models.Subject, extraTags ...string) (string, []string, models.TaxonomyField) {
	idx, err := getTaxonomyIndex()
	if err != nil {
		idx = &taxonomyIndex{
			SeriesCounts: make(map[string]int),
			TagCounts:    make(map[string]int),
		}
	}

	recSeriesScores, recTagScores := recommendTaxonomy(idx, subject)

	// 系列：已有值保持不变；为空时若命中高相似度推荐，则预填得分最高的一项
	seriesValue := strings.TrimSpace(subject.Series)
	if seriesValue == "" {
		seriesValue = pickTopName(recSeriesScores, idx.SeriesCounts)
	}
	seriesAll := sortedNamesByCount(idx.SeriesCounts)

	// 标签：仅展示已选标签 + 标题相似度命中的推荐标签，无命中则不展示
	selectedTags := helpers.SplitTaxonomy(subject.Tag)
	tagField := models.TaxonomyField{
		All: sortedNamesByCount(idx.TagCounts),
	}

	used := make(map[string]bool)
	for _, name := range selectedTags {
		if used[name] {
			continue
		}
		used[name] = true
		tagField.Primary = append(tagField.Primary, models.TaxonomyOption{
			Name:     name,
			Count:    idx.TagCounts[name],
			Selected: true,
		})
	}

	type scoredName struct {
		name  string
		score int
		count int
	}
	var recs []scoredName
	for name, score := range recTagScores {
		if used[name] || score < minRecScore {
			continue
		}
		recs = append(recs, scoredName{
			name:  name,
			score: score,
			count: idx.TagCounts[name],
		})
	}
	sort.Slice(recs, func(i, j int) bool {
		if recs[i].score != recs[j].score {
			return recs[i].score > recs[j].score
		}
		if recs[i].count != recs[j].count {
			return recs[i].count > recs[j].count
		}
		return recs[i].name < recs[j].name
	})

	for i, r := range recs {
		if i >= maxRecTags {
			break
		}
		used[r.name] = true
		tagField.Primary = append(tagField.Primary, models.TaxonomyOption{
			Name:        r.name,
			Count:       r.count,
			Recommended: true,
		})
	}

	for _, raw := range extraTags {
		name := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(raw), "#"))
		if name == "" || used[name] {
			continue
		}
		used[name] = true
		tagField.Primary = append(tagField.Primary, models.TaxonomyOption{
			Name:        name,
			Count:       idx.TagCounts[name],
			Recommended: true,
		})
	}

	return seriesValue, seriesAll, tagField
}

// InferSeriesFromTitle 从带有季数/部数/续集编号的标题中提取系列名（未命中返回空）
func InferSeriesFromTitle(title string) string {
	raw := strings.TrimSpace(title)
	if raw == "" {
		return ""
	}

	var prefix string
	if loc := seriesExplicitMarkerRe.FindStringIndex(raw); loc != nil && loc[0] > 0 {
		prefix = raw[:loc[0]]
	} else if loc := seriesTrailingSeqRe.FindStringIndex(raw); loc != nil {
		cut := loc[0]
		// 若匹配的是“非 ASCII 字符紧接 2~9”（如《流浪地球2》），需保留前面的中文字符
		tail := raw[loc[0]:]
		if len(tail) > 1 && tail[len(tail)-1] >= '2' && tail[len(tail)-1] <= '9' {
			beforeDigit := tail[:len(tail)-1]
			if strings.TrimSpace(strings.Trim(beforeDigit, ":：-—·")) != "" {
				cut = len(raw) - 1
			}
		}
		prefix = raw[:cut]
	}

	prefix = strings.TrimSpace(prefix)
	prefix = strings.TrimRight(prefix, " \t:：-—·/（([【")
	prefix = strings.TrimSpace(prefix)
	if !isMeaningfulLen(normalizeCompactRunes(prefix)) {
		return ""
	}
	return prefix
}

func recommendTaxonomy(idx *taxonomyIndex, subject models.Subject) (map[string]int, map[string]int) {
	seriesScores := make(map[string]int)
	tagScores := make(map[string]int)

	targetForms := extractTitleForms(subject.Title, subject.AltTitle)
	if len(targetForms) == 0 {
		return seriesScores, tagScores
	}

	// 1. 已有系列名直接命中标题或副标题（要求有效长度，避免极短词误命中）
	for seriesName := range idx.SeriesCounts {
		normSeries := normalizeCompactRunes(seriesName)
		if !isMeaningfulLen(normSeries) {
			continue
		}
		seriesStr := string(normSeries)
		for _, tf := range targetForms {
			if strings.Contains(string(tf.Full), seriesStr) {
				if seriesScores[seriesName] < 95 {
					seriesScores[seriesName] = 95
				}
				break
			}
		}
	}

	// 2. 仅比较标题和副标题相似度
	for _, rec := range idx.Records {
		if subject.UUID != "" && rec.UUID == subject.UUID {
			continue
		}
		if len(rec.TitleForms) == 0 {
			continue
		}

		bestScore := 0
		for _, tf := range targetForms {
			for _, rf := range rec.TitleForms {
				s := titleFormSimilarity(tf, rf)
				if s > bestScore {
					bestScore = s
				}
			}
		}

		if bestScore < minRecScore {
			continue
		}

		if rec.Series != "" {
			seriesScores[rec.Series] += bestScore
		}
		for _, t := range rec.TagList {
			tagScores[t] += bestScore
		}
	}

	return seriesScores, tagScores
}

func extractTitleForms(title, altTitle string) []titleForm {
	var forms []titleForm
	seen := make(map[string]struct{})

	for _, raw := range []string{title, altTitle} {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}

		cleaned := stripTitleNoise(raw)
		full := normalizeCompactRunes(cleaned)
		if len(full) < 2 {
			continue
		}

		var prefix []rune
		for _, sep := range []string{"：", ":", " - ", "—", "·", " "} {
			if idx := strings.Index(cleaned, sep); idx > 0 {
				candidate := normalizeCompactRunes(stripTitleNoise(cleaned[:idx]))
				if isMeaningfulLen(candidate) && len(candidate) < len(full) {
					prefix = candidate
					break
				}
			}
		}

		key := string(full) + "|" + string(prefix)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		forms = append(forms, titleForm{
			Full:   full,
			Prefix: prefix,
		})
	}

	return forms
}

func stripTitleNoise(raw string) string {
	s := strings.TrimSpace(raw)
	s = titleNoiseBracketRe.ReplaceAllString(s, " ")
	s = titleNoiseWordRe.ReplaceAllString(s, " ")
	for {
		trimmed := strings.TrimSpace(s)
		next := strings.TrimSpace(titleTrailingNumRe.ReplaceAllString(trimmed, ""))
		if next == trimmed || next == "" {
			s = trimmed
			break
		}
		s = next
	}
	return s
}

func normalizeCompactRunes(s string) []rune {
	var out []rune
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			out = append(out, r)
		}
	}
	return out
}

func isMeaningfulLen(r []rune) bool {
	if len(r) < 2 {
		return false
	}
	// 纯 ASCII 词要求至少 4 个字符，避免 2~3 字母缩写误匹配
	allASCII := true
	for _, ch := range r {
		if ch > 127 {
			allASCII = false
			break
		}
	}
	if allASCII && len(r) < 4 {
		return false
	}
	return true
}

func titleFormSimilarity(a, b titleForm) int {
	aFull, bFull := string(a.Full), string(b.Full)

	// 1. 清洗噪声后完全相同（如《进击的巨人 第一季》vs《进击的巨人 最终季》）
	if aFull == bFull && isMeaningfulLen(a.Full) {
		return 100
	}

	// 2. 主标题前缀完全一致（如《指环王：护戒使者》vs《指环王：双塔奇兵》、《三体》vs《三体：黑暗森林》）
	aMain := a.Full
	if len(a.Prefix) > 0 {
		aMain = a.Prefix
	}
	bMain := b.Full
	if len(b.Prefix) > 0 {
		bMain = b.Prefix
	}
	if string(aMain) == string(bMain) && isMeaningfulLen(aMain) {
		return 90
	}

	// 3. 根据长度与相同字数（公共前缀 + 相同字符数 + 最长公共子串）打分
	return runeLengthSimilarity(a.Full, b.Full)
}

func runeLengthSimilarity(a, b []rune) int {
	lenA, lenB := len(a), len(b)
	if lenA < 2 || lenB < 2 {
		return 0
	}
	minLen, maxLen := lenA, lenB
	if lenA > lenB {
		minLen, maxLen = lenB, lenA
	}

	// 公共前缀长度（如《哈利波特与魔法石》vs《哈利波特与密室》）
	prefixLen := 0
	for prefixLen < minLen && a[prefixLen] == b[prefixLen] {
		prefixLen++
	}
	if prefixLen >= 3 && float64(prefixLen)/float64(maxLen) >= 0.45 {
		return int(float64(prefixLen) / float64(maxLen) * 85)
	}

	// 相同字数 + 最长公共连续子串，避免仅靠单字巧合误匹配
	shared := sharedRuneCount(a, b)
	lcs := longestCommonSubstrLen(a, b)
	if shared < 3 || lcs < 3 {
		return 0
	}

	ratio := float64(2*shared) / float64(lenA+lenB)
	if ratio >= 0.6 {
		return int(ratio * 80)
	}
	return 0
}

func sharedRuneCount(a, b []rune) int {
	counts := make(map[rune]int, len(a))
	for _, r := range a {
		counts[r]++
	}
	shared := 0
	for _, r := range b {
		if counts[r] > 0 {
			shared++
			counts[r]--
		}
	}
	return shared
}

func longestCommonSubstrLen(a, b []rune) int {
	prev := make([]int, len(b)+1)
	best := 0
	for i := 1; i <= len(a); i++ {
		curr := make([]int, len(b)+1)
		for j := 1; j <= len(b); j++ {
			if a[i-1] == b[j-1] {
				curr[j] = prev[j-1] + 1
				if curr[j] > best {
					best = curr[j]
				}
			}
		}
		prev = curr
	}
	return best
}

func pickTopName(scores map[string]int, counts map[string]int) string {
	bestName := ""
	bestScore := minRecScore - 1
	bestCount := -1
	for name, score := range scores {
		if score < minRecScore {
			continue
		}
		c := counts[name]
		if score > bestScore || (score == bestScore && (c > bestCount || (c == bestCount && name < bestName))) {
			bestName = name
			bestScore = score
			bestCount = c
		}
	}
	return bestName
}

func sortedNamesByCount(counts map[string]int) []string {
	names := make([]string, 0, len(counts))
	for name := range counts {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool {
		if counts[names[i]] != counts[names[j]] {
			return counts[names[i]] > counts[names[j]]
		}
		return names[i] < names[j]
	})
	return names
}
