package controller

import (
	"net/http"
	"path/filepath"
	"strconv"

	"autonovel-go/config"
	"autonovel-go/model"
	"autonovel-go/service"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type NovelController struct {
	DB *gorm.DB
}

func NewNovelController() (*NovelController, error) {
	db, err := config.DB()
	if err != nil {
		return nil, err
	}
	return &NovelController{DB: db}, nil
}

func (nc *NovelController) Register(rg *gin.RouterGroup) {
	rg.GET("/novels", nc.ListNovels)
	rg.GET("/novels/:id", nc.GetNovelDetail)
	rg.GET("/novels/:id/export", nc.ExportNovel)
	rg.GET("/stats", nc.GetStats)
	rg.POST("/chapters/:id/generate", nc.GenerateChapter)
	rg.POST("/novels/:id/extend", nc.ExtendNovelOutline)
}

func (nc *NovelController) ListNovels(c *gin.Context) {
	var novels []model.Novel
	if err := nc.DB.
		Order("id desc").
		Find(&novels).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, novels)
}

func (nc *NovelController) GetNovelDetail(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}

	var novel model.Novel
	q := nc.DB.
		Preload("Characters", func(db *gorm.DB) *gorm.DB { return db.Order("id asc") }).
		Preload("Chapters", func(db *gorm.DB) *gorm.DB { return db.Order("number asc") }).
		First(&novel, uint(id))

	if q.Error != nil {
		if q.Error == gorm.ErrRecordNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "novel not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": q.Error.Error()})
		return
	}

	c.JSON(http.StatusOK, novel)
}

func (nc *NovelController) GenerateChapter(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}

	if err := service.GenerateChapterContent(uint(id)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true})
}

func (nc *NovelController) ExtendNovelOutline(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}

	if err := service.ExtendNovelOutline(uint(id)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true})
}

func (nc *NovelController) ExportNovel(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}

	filePath, err := service.ExportNovelToTXT(uint(id))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	fileName := filepath.Base(filePath)
	c.FileAttachment(filePath, fileName)
}

func (nc *NovelController) GetStats(c *gin.Context) {
	var totalNovels int64
	var totalCharacters int64
	var totalChapters int64
	var totalWords int64

	if err := nc.DB.Model(&model.Novel{}).Count(&totalNovels).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if err := nc.DB.Model(&model.Character{}).Count(&totalCharacters).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if err := nc.DB.Model(&model.Chapter{}).Count(&totalChapters).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if err := nc.DB.Model(&model.Chapter{}).
		Where("status = ?", model.ChapterStatusGenerated).
		Select("COALESCE(SUM(word_count), 0)").
		Scan(&totalWords).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"total_novels":     totalNovels,
		"total_characters": totalCharacters,
		"total_chapters":   totalChapters,
		"total_words":      totalWords,
	})
}
