package handlers

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/scenery/mediax/cache"
	"github.com/scenery/mediax/config"
	"github.com/scenery/mediax/database"
	"github.com/scenery/mediax/dataops"
	"github.com/scenery/mediax/helpers"
	"github.com/scenery/mediax/models"
)

func GetSubject(uuidStr string) (models.Subject, error) {
	cacheSubjectKey := fmt.Sprintf("subject:%s", uuidStr)
	cachedSubject, found := cache.GetCache(cacheSubjectKey)
	if found {
		return cachedSubject.(models.Subject), nil
	}

	var subject models.Subject
	db := database.GetDB()

	err := db.Table("subject").Where("uuid = ?", uuidStr).First(&subject).Error
	if err != nil {
		return subject, err
	}

	cache.SetCache(cacheSubjectKey, subject)
	return subject, nil
}

// 处理新增和编辑
func ManageSubject(w http.ResponseWriter, r *http.Request, uuidStr string) (string, error) {
	err := r.ParseMultipartForm(10 << 20) // 10 MB
	if err != nil {
		log.Printf("failed to parse multipart form: %v", err)
		return "", err
	}

	data := make(map[string]string)
	for key := range r.Form {
		if key == "summary" || key == "comment" {
			data[key] = r.FormValue(key)
		} else {
			data[key] = strings.TrimSpace(r.FormValue(key))
		}
	}
	data["series"] = strings.TrimSpace(r.FormValue("series"))
	data["tag"] = helpers.MergeTaxonomyValues(r.Form["tag_selected"], r.FormValue("tag_input"), true)

	if err := ValidateFormFields(data); err != nil {
		return "", err
	}

	manageType, _ := helpers.StringToInt(data["manage_type"])
	subjectType := data["subject_type"]

	if manageType == 3 || manageType == 4 {
		uuidStr = helpers.GenerateUUID()
	}

	externalURL := data["external_url"]

	hasImage := getHasImage(manageType, subjectType, uuidStr, externalURL)
	uploadedImage := false
	file, header, err := r.FormFile("image")
	if err == nil {
		defer file.Close()
		if header.Size > config.MaxUploadSize {
			err = fmt.Errorf("uploaded image size %dM exceeds limit %dM", header.Size/1024/1024, config.MaxUploadSize/1024/1024)
			log.Printf("Upload failed for %s/%s: %v", subjectType, uuidStr, err)
			return "", err
		}

		hasImage = 1
		uploadedImage = true

		err = dataops.SaveUploadedImage(file, subjectType, uuidStr)
		if err != nil {
			log.Printf("Failed to process uploaded image for %s/%s: %v", subjectType, uuidStr, err)
			return "", err
		}
	}

	switch manageType {
	case 2:
		err = updateSubject(uuidStr, data, hasImage)
	case 3, 4:
		err = addSubject(uuidStr, data, hasImage)
		if err == nil && manageType == 4 {
			if uploadedImage {
				dataops.RemovePreDownloadedImage(externalURL)
			} else if hasImage == 1 {
				dataops.MovePreDownloadedImage(subjectType, externalURL, uuidStr)
			}
		}
	}
	if err != nil {
		return "", err
	}

	subjectURL := helpers.WithBaseURL(fmt.Sprintf("/%s/%s", subjectType, uuidStr))
	return subjectURL, nil
}

func updateSubject(uuidStr string, data map[string]string, hasImage int) error {
	db := database.GetDB()
	var subject models.Subject
	var err error

	err = db.Table("subject").Where("uuid = ?", uuidStr).Take(&subject).Error
	if err != nil {
		return err
	}

	subjectTypeOld := subject.SubjectType

	subjectTypeNew := data["subject_type"]
	subjectStatusNew, err := helpers.StringToInt(data["status"])
	if err != nil {
		return err
	}

	if hasImage == 0 {
		imagePath := filepath.Join(config.ImageDir, subjectTypeOld, uuidStr+".jpg")
		if _, err := os.Stat(imagePath); err == nil {
			hasImage = 1
		}
	}

	subject.SubjectType = subjectTypeNew
	subject.Title = data["title"]
	subject.AltTitle = data["alt_title"]
	subject.Series = data["series"]
	subject.Tag = data["tag"]
	subject.Creator = data["creator"]
	subject.Press = data["press"]
	subject.Status = subjectStatusNew
	subject.Rating, err = helpers.StringToInt(data["rating"])
	if err != nil {
		return err
	}
	subject.ExternalURL = data["external_url"]
	subject.HasImage = hasImage
	subject.Summary = data["summary"]
	subject.Comment = data["comment"]
	subject.PubDate = data["pub_date"]
	subject.MarkDate = data["mark_date"]
	subject.UpdatedAt = helpers.GetTimestamp()

	cache.DeleteCache(fmt.Sprintf("subject:%s", uuidStr))
	cache.ClearCommonCache(subjectTypeOld)
	cache.ClearPageCache(subjectTypeOld)
	cache.ClearSearchCache()
	cache.ClearTaxonomyCache()

	if subjectTypeOld != subjectTypeNew {
		dataops.MoveImage(subjectTypeOld, subjectTypeNew, uuidStr)
		cache.ClearCommonCache(subjectTypeNew)
		cache.ClearPageCache(subjectTypeNew)
	}
	return db.Save(&subject).Error
}

func addSubject(uuidStr string, data map[string]string, hasImage int) error {
	db := database.GetDB()
	var subject models.Subject
	var err error

	subjectStatus, err := helpers.StringToInt(data["status"])
	if err != nil {
		return err
	}
	subjectType := data["subject_type"]
	subject.UUID = uuidStr
	subject.SubjectType = subjectType
	subject.Title = data["title"]
	subject.AltTitle = data["alt_title"]
	subject.Series = data["series"]
	subject.Tag = data["tag"]
	subject.Creator = data["creator"]
	subject.Press = data["press"]
	subject.Status = subjectStatus
	subject.Rating, err = helpers.StringToInt(data["rating"])
	if err != nil {
		return err
	}
	subject.ExternalURL = data["external_url"]
	subject.HasImage = hasImage
	subject.Summary = data["summary"]
	subject.Comment = data["comment"]
	subject.PubDate = data["pub_date"]
	subject.MarkDate = data["mark_date"]
	subject.CreatedAt = helpers.GetTimestamp()
	subject.UpdatedAt = helpers.GetTimestamp()

	err = db.Create(&subject).Error
	if err != nil {
		return err
	}

	cache.ClearCommonCache(subjectType)
	cache.ClearPageCache(subjectType)
	cache.ClearSearchCache()
	cache.ClearTaxonomyCache()
	return nil
}

func ManageDelSubject(uuidStr, subjectType string) error {
	db := database.GetDB()

	var subject models.Subject
	err := db.Select("status").Where("uuid = ?", uuidStr).First(&subject).Error
	if err != nil {
		return err
	}

	err = db.Where("uuid = ?", uuidStr).Delete(&subject).Error
	if err != nil {
		return err
	}

	err = dataops.DeleteImage(subjectType, uuidStr)
	if err != nil {
		return err
	}

	cache.DeleteCache(fmt.Sprintf("subject:%s", uuidStr))
	cache.ClearCommonCache(subjectType)
	cache.ClearPageCache(subjectType)
	cache.ClearSearchCache()
	cache.ClearTaxonomyCache()
	return nil
}

func getHasImage(manageType int, subjectType, uuidStr, externalURL string) int {
	var imagePath string

	if manageType == 2 {
		imagePath = filepath.Join(config.ImageDir, subjectType, uuidStr+".jpg")
		if _, err := os.Stat(imagePath); err == nil {
			return 1
		}
	}

	if manageType == 4 {
		imageName, err := dataops.PreDownloadImageName(externalURL)
		if err != nil {
			return 0
		}
		imageFilePath := filepath.Join(config.ImageDir, "temp", imageName)
		if info, err := os.Stat(imageFilePath); err == nil && info.Size() > 0 {
			return 1
		}
	}

	return 0
}

func FindSubjectByExternalURL(externalURL string) (*models.Subject, error) {
	db := database.GetDB()
	trimmed := strings.TrimRight(strings.TrimSpace(externalURL), "/")
	if trimmed == "" {
		return nil, nil
	}
	var existing models.Subject
	err := db.Model(&models.Subject{}).
		Select("uuid, subject_type, title").
		Where("external_url = ? OR external_url = ?", trimmed, trimmed+"/").
		Limit(1).
		Find(&existing).Error
	if err != nil {
		return nil, err
	}
	if existing.UUID == "" {
		return nil, nil
	}
	return &existing, nil
}

func CheckSubjectExistence(externalURL string) error {
	existing, err := FindSubjectByExternalURL(externalURL)
	if err != nil {
		return err
	}
	if existing != nil {
		return fmt.Errorf("subject with external URL <%s> already exists: %s", externalURL, existing.UUID)
	}
	return nil
}

func ValidateFormFields(data map[string]string) error {
	requiredFields := []string{"manage_type", "subject_type", "title", "status", "rating", "mark_date"}

	for _, field := range requiredFields {
		value, exists := data[field]
		if !exists || strings.TrimSpace(value) == "" {
			return fmt.Errorf("missing required field: %s", field)
		}
	}

	validators := []struct {
		value    string
		validate func(string) (bool, error)
	}{
		{data["subject_type"], ValidateSubjectType},
		{data["manage_type"], ValidateManageType},
		{data["status"], ValidateStatus},
		{data["rating"], ValidateRating},
		{data["mark_date"], ValidateMarkDate},
	}

	for _, v := range validators {
		valid, err := v.validate(v.value)
		if err != nil || !valid {
			return err
		}
	}

	return nil
}

func ValidateSubjectType(subjectType string) (bool, error) {
	for _, c := range helpers.GetCategories() {
		if c == subjectType {
			return true, nil
		}
	}
	return false, errors.New("invalid subject type")
}

func ValidateManageType(value string) (bool, error) {
	i, err := helpers.StringToInt(value)
	if err != nil || (i != 2 && i != 3 && i != 4) {
		return false, errors.New("invalid manage type: must be 2, 3, or 4")
	}
	return true, nil
}

func ValidateStatus(value string) (bool, error) {
	i, err := helpers.StringToInt(value)
	if err != nil || i < 1 || i > 5 {
		return false, errors.New("invalid status: must be between 1 and 5")
	}
	return true, nil
}

func ValidateRating(value string) (bool, error) {
	i, err := helpers.StringToInt(value)
	if err != nil || i < 0 || i > 10 {
		return false, errors.New("invalid rating: must be between 0 and 10")
	}
	return true, nil
}

func ValidateMarkDate(value string) (bool, error) {
	_, err := time.Parse("2006-01-02", value)
	if err != nil {
		return false, errors.New("invalid mark date: format must be YYYY-MM-DD")
	}
	return true, nil
}
