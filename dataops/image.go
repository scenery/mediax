package dataops

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	_ "golang.org/x/image/webp"

	"github.com/scenery/mediax/config"
	"github.com/scenery/mediax/database"
	"golang.org/x/image/draw"
)

func SaveRemoteImage(imageURL, imageFilePath string, interval bool) error {
	if strings.TrimSpace(imageURL) == "" {
		return errors.New("empty image URL")
	}

	req, err := http.NewRequest("GET", imageURL, nil)
	if err != nil {
		return fmt.Errorf("failed to create request for URL %s: %v", imageURL, err)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:140.0) Gecko/20100101 Firefox/140.0")
	req.Header.Set("Accept", "image/jpeg,image/png,image/webp,image/gif,*/*;q=0.8")
	req.Header.Set("Accept-Language", "zh,en-US;q=0.7,en;q=0.3")
	req.Header.Set("Connection", "keep-alive")

	client := &http.Client{
		Timeout: 10 * time.Second,
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to download image from URL %s: %v", imageURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		io.Copy(io.Discard, resp.Body)
		return fmt.Errorf("failed to download image from URL %s, status code: %d", imageURL, resp.StatusCode)
	}

	contentType := strings.ToLower(resp.Header.Get("Content-Type"))
	if contentType != "" && !strings.HasPrefix(contentType, "image/") && !strings.HasPrefix(contentType, "application/octet-stream") {
		io.Copy(io.Discard, resp.Body)
		return fmt.Errorf("failed to download image from URL %s, unexpected content-type: %s", imageURL, contentType)
	}

	rawData, err := io.ReadAll(io.LimitReader(resp.Body, config.MaxUploadSize+1))
	if err != nil {
		return fmt.Errorf("failed to read image from URL %s: %v", imageURL, err)
	}
	if len(rawData) == 0 {
		return fmt.Errorf("failed to download image from URL %s: empty response body", imageURL)
	}
	if len(rawData) > config.MaxUploadSize {
		return fmt.Errorf("failed to download image from URL %s: exceeds size limit", imageURL)
	}

	detectedType := http.DetectContentType(rawData)
	if detectedType == "image/jpeg" {
		if err := os.WriteFile(imageFilePath, rawData, 0644); err != nil {
			os.Remove(imageFilePath)
			return fmt.Errorf("failed to save image from URL %s: %v", imageURL, err)
		}
	} else {
		img, _, err := image.Decode(bytes.NewReader(rawData))
		if err != nil {
			return fmt.Errorf("failed to decode remote image from URL %s (%s): %v", imageURL, detectedType, err)
		}
		file, err := os.Create(imageFilePath)
		if err != nil {
			return fmt.Errorf("failed to create file for image %s: %v", imageURL, err)
		}
		encodeErr := jpeg.Encode(file, img, &jpeg.Options{Quality: 90})
		closeErr := file.Close()
		if encodeErr != nil {
			os.Remove(imageFilePath)
			return fmt.Errorf("failed to encode image from URL %s to JPEG: %v", imageURL, encodeErr)
		}
		if closeErr != nil {
			os.Remove(imageFilePath)
			return fmt.Errorf("failed to close image file %s: %v", imageFilePath, closeErr)
		}
	}

	if interval {
		time.Sleep(1 * time.Second)
	}

	return nil
}

func SaveUploadedImage(file io.Reader, subjectType, uuidStr string) error {
	targetFileName := uuidStr + ".jpg"
	targetDir := filepath.Join(config.ImageDir, subjectType)
	targetPath := filepath.Join(targetDir, targetFileName)

	if err := os.MkdirAll(targetDir, os.ModePerm); err != nil {
		return err
	}

	img, _, err := image.Decode(file)
	if err != nil {
		return fmt.Errorf("decoding uploaded image: %w", err)
	}

	outFile, err := os.Create(targetPath)
	if err != nil {
		return fmt.Errorf("creating target file %s: %w", targetPath, err)
	}

	encodeErr := jpeg.Encode(outFile, img, &jpeg.Options{Quality: 90})
	closeErr := outFile.Close()
	if encodeErr != nil {
		os.Remove(targetPath)
		return fmt.Errorf("encoding image to JPEG and saving to %s: %w", targetPath, encodeErr)
	}
	if closeErr != nil {
		os.Remove(targetPath)
		return fmt.Errorf("closing target file %s: %w", targetPath, closeErr)
	}

	if err := saveThumbnailFromImage(img, subjectType, uuidStr); err != nil {
		log.Printf("Failed to generate thumbnail for %s/%s: %v", subjectType, uuidStr, err)
		return fmt.Errorf("generating thumbnail for %s/%s: %w", subjectType, uuidStr, err)
	}

	return nil
}

func DeleteImage(subjectType, uuidStr string) error {
	var err error

	imagePath := filepath.Join(config.ImageDir, subjectType, uuidStr+".jpg")
	if _, err := os.Stat(imagePath); os.IsNotExist(err) {
		return nil
	}
	err = os.Remove(imagePath)
	if err != nil {
		return err
	}

	thumbnailPath := filepath.Join(config.ThumbnailDir, subjectType, uuidStr+".jpg")
	if _, err := os.Stat(thumbnailPath); os.IsNotExist(err) {
		return nil
	}
	err = os.Remove(thumbnailPath)
	if err != nil {
		return err
	}

	return nil
}

func MoveImage(subjectTypeOld, subjectTypeNew, uuidStr string) {
	var err error
	fileName := fmt.Sprintf("%s.jpg", uuidStr)

	err = moveFile(config.ImageDir, subjectTypeOld, subjectTypeNew, fileName)
	if err != nil {
		log.Printf("Error moving original image for UUID %s: %v", uuidStr, err)
		return
	}

	err = moveFile(config.ThumbnailDir, subjectTypeOld, subjectTypeNew, fileName)
	if err != nil {
		log.Printf("Error moving thumbnail image for UUID %s: %v", uuidStr, err)
		return
	}
}

func moveFile(baseDir, subjectTypeOld, subjectTypeNew, fileName string) error {
	sourcePath := filepath.Join(baseDir, subjectTypeOld, fileName)

	if _, err := os.Stat(sourcePath); os.IsNotExist(err) {
		return fmt.Errorf("source file does not exist: %s", sourcePath)
	} else if err != nil {
		return fmt.Errorf("failed to stat source file %s: %w", sourcePath, err)
	}

	destDir := filepath.Join(baseDir, subjectTypeNew)
	if err := os.MkdirAll(destDir, 0755); err != nil {
		return fmt.Errorf("failed to create destination directory %s: %w", destDir, err)
	}

	destPath := filepath.Join(destDir, fileName)

	if err := os.Rename(sourcePath, destPath); err != nil {
		return fmt.Errorf("failed to rename/move file from %s to %s: %w", sourcePath, destPath, err)
	}

	return nil
}

func PreDownloadImage(imageURL, externalURL string) {
	imageName, err := PreDownloadImageName(externalURL)
	if err != nil {
		log.Print(err)
		return
	}

	imageDir := filepath.Join(config.ImageDir, "temp")
	err = os.MkdirAll(imageDir, os.ModePerm)
	if err != nil {
		log.Print(err)
		return
	}

	imageFilePath := filepath.Join(imageDir, imageName)
	os.Remove(imageFilePath)
	err = SaveRemoteImage(imageURL, imageFilePath, false)
	if err != nil {
		os.Remove(imageFilePath)
		log.Print(err)
		return
	}
}

func PreDownloadImageName(externalURL string) (string, error) {
	tmdbPattern := regexp.MustCompile(`^https://(?:www\.)?themoviedb\.org/(movie|tv)/(\d+)(?:-[^/?#]*)?/?(?:\?.*)?$`)
	if matches := tmdbPattern.FindStringSubmatch(externalURL); len(matches) == 3 {
		return fmt.Sprintf("tmdb-%s-%s.jpg", matches[1], matches[2]), nil
	}

	neodbPattern := regexp.MustCompile(`^https?://(?:www\.)?neodb\.social/(book|movie|tv/season|tv|game)/([A-Za-z0-9_-]+)/?(?:[?#].*)?$`)
	if matches := neodbPattern.FindStringSubmatch(externalURL); len(matches) == 3 {
		mediaSlug := strings.ReplaceAll(matches[1], "/", "-")
		return fmt.Sprintf("neodb-%s-%s.jpg", mediaSlug, matches[2]), nil
	}

	var imageName string
	pattern := regexp.MustCompile(`^https://(?:book|movie|www)?\.?(douban|bgm|bangumi)\.(?:com|tv)/(?:game|subject)/(\d+)/?$`)
	matched := pattern.MatchString(externalURL)
	if !matched {
		return imageName, errors.New("failed to get image name: unknown link source")
	}
	matches := pattern.FindStringSubmatch(externalURL)
	subjectType, subjectID := matches[1], matches[2]

	imageName = fmt.Sprintf("%s-%s.jpg", subjectType, subjectID)
	return imageName, nil
}

func MovePreDownloadedImage(subjectType, externalURL, uuidStr string) {
	imageName, err := PreDownloadImageName(externalURL)
	if err != nil {
		log.Print(err)
		return
	}

	sourceFilePath := filepath.Join(config.ImageDir, "temp", imageName)
	if _, err := os.Stat(sourceFilePath); os.IsNotExist(err) {
		log.Print(err)
		return
	}

	destDir := filepath.Join(config.ImageDir, subjectType)
	err = os.MkdirAll(destDir, os.ModePerm)
	if err != nil {
		log.Print(err)
		return
	}

	destFileName := fmt.Sprintf("%s.jpg", uuidStr)
	destFilePath := filepath.Join(destDir, destFileName)

	err = os.Rename(sourceFilePath, destFilePath)
	if err != nil {
		log.Print(err)
		return
	}

	err = GenerateThumbnail(subjectType, uuidStr, true)
	if err != nil {
		log.Printf("Failed to generate thumbnail for %s/%s: %v", subjectType, uuidStr, err)
	}
}

func RemovePreDownloadedImage(externalURL string) {
	imageName, err := PreDownloadImageName(externalURL)
	if err != nil {
		return
	}
	tempPath := filepath.Join(config.ImageDir, "temp", imageName)
	if err := os.Remove(tempPath); err != nil && !os.IsNotExist(err) {
		log.Printf("Warning: failed to remove temp image %s: %v", tempPath, err)
	}
}

func CleanTempImages(maxAge time.Duration) {
	tempDir := filepath.Join(config.ImageDir, "temp")
	entries, err := os.ReadDir(tempDir)
	if err != nil {
		if !os.IsNotExist(err) {
			log.Printf("Warning: failed to read temp image dir %s: %v", tempDir, err)
		}
		return
	}

	cutoff := time.Now().Add(-maxAge)
	removed := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if info.ModTime().Before(cutoff) {
			path := filepath.Join(tempDir, entry.Name())
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				log.Printf("Warning: failed to remove stale temp image %s: %v", path, err)
				continue
			}
			removed++
		}
	}
	if removed > 0 {
		log.Printf("Cleaned up %d stale temporary cover image(s).", removed)
	}
}

func GenerateThumbnail(subjectType, uuid string, force bool) error {
	originalFileName := uuid + ".jpg"
	originalPath := filepath.Join(config.ImageDir, subjectType, originalFileName)

	thumbnailFileName := uuid + ".jpg"
	thumbnailPath := filepath.Join(config.ThumbnailDir, subjectType, thumbnailFileName)

	if !force {
		if _, err := os.Stat(thumbnailPath); err == nil {
			return nil
		} else if !os.IsNotExist(err) {
			return fmt.Errorf("checking thumbnail existence %s: %w", thumbnailPath, err)
		}
	}

	originalFile, err := os.Open(originalPath)
	if err != nil {
		return fmt.Errorf("opening original image %s: %w", originalPath, err)
	}
	defer originalFile.Close()

	img, _, err := image.Decode(originalFile)
	if err != nil {
		return fmt.Errorf("decoding image %s: %w", originalPath, err)
	}

	return saveThumbnailFromImage(img, subjectType, uuid)
}

func saveThumbnailFromImage(img image.Image, subjectType, uuid string) error {
	thumbnailDir := filepath.Join(config.ThumbnailDir, subjectType)
	thumbnailPath := filepath.Join(thumbnailDir, uuid+".jpg")

	originalWidth := img.Bounds().Dx()
	originalHeight := img.Bounds().Dy()
	var targetImg image.Image

	if originalWidth > config.ThumbnailWidth && originalHeight > config.ThumbnailHeight {
		scaleW := float64(config.ThumbnailWidth) / float64(originalWidth)
		scaleH := float64(config.ThumbnailHeight) / float64(originalHeight)
		scale := math.Max(scaleW, scaleH)

		newWidth := int(math.Round(float64(originalWidth) * scale))
		newHeight := int(math.Round(float64(originalHeight) * scale))
		if newWidth < 1 {
			newWidth = 1
		}
		if newHeight < 1 {
			newHeight = 1
		}

		dst := image.NewRGBA(image.Rect(0, 0, newWidth, newHeight))
		draw.CatmullRom.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Src, nil)
		targetImg = dst
	} else {
		targetImg = img
	}

	if err := os.MkdirAll(thumbnailDir, 0755); err != nil {
		return fmt.Errorf("creating thumbnail directory %s: %w", thumbnailDir, err)
	}

	thumbnailFile, err := os.Create(thumbnailPath)
	if err != nil {
		return fmt.Errorf("creating thumbnail file %s: %w", thumbnailPath, err)
	}

	encodeErr := jpeg.Encode(thumbnailFile, targetImg, &jpeg.Options{Quality: config.ThumbnailQuality})
	closeErr := thumbnailFile.Close()
	if encodeErr != nil {
		os.Remove(thumbnailPath)
		return fmt.Errorf("encoding thumbnail %s: %w", thumbnailPath, encodeErr)
	}
	if closeErr != nil {
		os.Remove(thumbnailPath)
		return fmt.Errorf("closing thumbnail file %s: %w", thumbnailPath, closeErr)
	}

	return nil
}

func GenerateThumbnailFlag() {
	db := database.GetDB()

	type subject struct {
		UUID        string
		SubjectType string
	}

	var subjects []subject
	result := db.Table("subject").
		Select("uuid", "subject_type").
		Where("has_image = ?", 1).
		Find(&subjects)

	if result.Error != nil {
		log.Fatalf("Failed to query subjects with images: %v", result.Error)
	}

	log.Printf("Found %d subjects with images. Generating thumbnails...", len(subjects))

	generatedCount := 0
	errorCount := 0

	for _, subject := range subjects {
		err := GenerateThumbnail(subject.SubjectType, subject.UUID, false)
		if err != nil {
			log.Printf("Error generating thumbnail for %s/%s: %v", subject.SubjectType, subject.UUID, err)
			errorCount++
		} else {
			generatedCount++
			if generatedCount%100 == 0 {
				log.Printf("Processed %d subjects...", generatedCount)
			}
		}
	}

	log.Printf("Thumbnail generation finished. Total processed: %d, Errors: %d.", generatedCount, errorCount)
}
