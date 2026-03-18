package service

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"autonovel-go/config"
	"autonovel-go/model"

	"gorm.io/gorm"
)

var invalidFileChars = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1F]`)

// ExportNovelToTXT exports a novel into a TXT file and returns the file path.
func ExportNovelToTXT(novelID uint) (string, error) {
	db, err := config.DB()
	if err != nil {
		return "", fmt.Errorf("db init failed: %w", err)
	}

	var novel model.Novel
	if err := db.First(&novel, novelID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", fmt.Errorf("novel not found: %d", novelID)
		}
		return "", err
	}

	var chapters []model.Chapter
	if err := db.Where("novel_id = ? AND status = ?", novelID, model.ChapterStatusGenerated).
		Order("number asc").
		Find(&chapters).Error; err != nil {
		return "", err
	}

	if err := os.MkdirAll("exports", 0o755); err != nil {
		return "", err
	}

	filename := safeTXTFileName(novelID, novel.Title)
	filePath := filepath.Join("exports", filename)

	f, err := os.Create(filePath)
	if err != nil {
		return "", err
	}
	defer f.Close()

	w := bufio.NewWriterSize(f, 1024*64)
	defer w.Flush()

	title := strings.TrimSpace(novel.Title)
	if title == "" {
		title = fmt.Sprintf("Novel-%d", novelID)
	}

	_, _ = fmt.Fprintf(w, "书名：《%s》\n\n", title)
	if strings.TrimSpace(novel.WorldSetting) != "" {
		_, _ = fmt.Fprintf(w, "前言 / 世界观：\n%s\n", strings.TrimSpace(novel.WorldSetting))
	}

	for _, ch := range chapters {
		_, _ = fmt.Fprintf(w, "\n\n第 %d 章 %s\n\n", ch.Number, strings.TrimSpace(ch.Title))
		_, _ = fmt.Fprintln(w, strings.TrimSpace(ch.Content))
	}

	return filePath, nil
}

func safeTXTFileName(novelID uint, title string) string {
	t := strings.TrimSpace(title)
	if t == "" {
		t = "novel"
	}
	t = invalidFileChars.ReplaceAllString(t, "_")
	t = strings.Trim(t, " .")
	if len([]rune(t)) > 60 {
		t = string([]rune(t)[:60])
	}
	return fmt.Sprintf("%d_%s.txt", novelID, t)
}
