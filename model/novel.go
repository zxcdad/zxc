package model

import "gorm.io/gorm"

type NovelStatus string

const (
	NovelStatusDraft     NovelStatus = "draft"
	NovelStatusOngoing   NovelStatus = "ongoing"
	NovelStatusCompleted NovelStatus = "completed"
)

type ChapterStatus string

const (
	ChapterStatusPending   ChapterStatus = "pending"
	ChapterStatusGenerated ChapterStatus = "generated"
	ChapterStatusPublished ChapterStatus = "published"
	ChapterStatusFailed    ChapterStatus = "failed"
)

// Novel 小说主表
type Novel struct {
	gorm.Model

	Title        string      `gorm:"type:varchar(255);not null;index"`
	Genre        string      `gorm:"type:varchar(100)"`
	TargetStyle  string      `gorm:"type:varchar(100)"`
	WorldSetting string      `gorm:"type:text"`
	OutlineJSON  string      `gorm:"type:longtext"` // 例如 100 章简要大纲，JSON 存储
	Status       NovelStatus `gorm:"type:varchar(20);not null;default:'draft'"`

	Characters []Character `gorm:"constraint:OnUpdate:CASCADE,OnDelete:CASCADE;"`
	Chapters   []Chapter   `gorm:"constraint:OnUpdate:CASCADE,OnDelete:CASCADE;"`
}

// Character 角色表
type Character struct {
	gorm.Model

	NovelID uint   `gorm:"not null;index"`
	Name    string `gorm:"type:varchar(100);not null;index"`
	Role    string `gorm:"type:varchar(100)"` // 主角/反派/配角等
	Profile string `gorm:"type:text"`         // 人设描述
}

// Chapter 章节表
type Chapter struct {
	gorm.Model

	NovelID uint `gorm:"not null;index;uniqueIndex:idx_novel_chapter_number"`

	Number    int           `gorm:"not null;index;uniqueIndex:idx_novel_chapter_number"` // 第几章
	Title     string        `gorm:"type:varchar(255);not null"`
	Summary   string        `gorm:"type:text"`         // 可选：章节摘要/回顾
	Content   string        `gorm:"type:longtext"`     // 正文（长文本）
	NextHook  string        `gorm:"type:varchar(255)"` // 下一章悬念钩子
	Status    ChapterStatus `gorm:"type:varchar(20);not null;default:'pending'"`
	WordCount int           `gorm:"not null;default:0"` // 章节字数统计
}
