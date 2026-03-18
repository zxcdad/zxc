package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"autonovel-go/config"
	"autonovel-go/model"

	"github.com/sashabaranov/go-openai"
	"gorm.io/gorm"
)

type chapterGenDTO struct {
	Content  string `json:"content"`
	Summary  string `json:"summary"`
	NextHook string `json:"next_hook"`
}

func GenerateChapterContent(chapterID uint) error {
	db, err := config.DB()
	if err != nil {
		return fmt.Errorf("db init failed: %w", err)
	}

	var ch model.Chapter
	if err := db.First(&ch, chapterID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("chapter not found: %d", chapterID)
		}
		return err
	}

	var novel model.Novel
	if err := db.Preload("Characters", func(db *gorm.DB) *gorm.DB {
		return db.Order("id asc")
	}).First(&novel, ch.NovelID).Error; err != nil {
		return fmt.Errorf("novel load failed: %w", err)
	}

	recentRecap := loadRecentRecap(db, ch.NovelID, ch.Number)

	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" || apiKey == "你的key" {
		return errors.New("missing OPENAI_API_KEY")
	}

	baseURL := os.Getenv("OPENAI_BASE_URL")
	if baseURL == "" {
		baseURL = "https://api.chatanywhere.tech/v1"
	}

	modelName := os.Getenv("OPENAI_MODEL")
	if modelName == "" {
		modelName = "gpt-3.5-turbo"
	}

	oaCfg := openai.DefaultConfig(apiKey)
	oaCfg.BaseURL = baseURL
	client := openai.NewClientWithConfig(oaCfg)

	sysPrompt := buildChapterSystemPrompt(novel)
	userPrompt := buildChapterUserPrompt(recentRecap, ch.Number, ch.Title)

	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()

	resp, err := client.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
		Model: modelName,
		Messages: []openai.ChatCompletionMessage{
			{Role: openai.ChatMessageRoleSystem, Content: sysPrompt},
			{Role: openai.ChatMessageRoleUser, Content: userPrompt},
		},
		Temperature:     0.85,
		PresencePenalty: 0.6,
	})
	if err != nil {
		_ = db.Model(&model.Chapter{}).Where("id = ?", ch.ID).Update("status", model.ChapterStatusFailed).Error
		return fmt.Errorf("openai call failed: %w", err)
	}
	if len(resp.Choices) == 0 {
		_ = db.Model(&model.Chapter{}).Where("id = ?", ch.ID).Update("status", model.ChapterStatusFailed).Error
		return errors.New("openai returned empty choices")
	}

	raw := strings.TrimSpace(resp.Choices[0].Message.Content)
	raw = trimCodeFences(raw)

	var dto chapterGenDTO
	if err := json.Unmarshal([]byte(raw), &dto); err != nil {
		_ = db.Model(&model.Chapter{}).Where("id = ?", ch.ID).Update("status", model.ChapterStatusFailed).Error
		return fmt.Errorf("invalid json from model: %w; raw=%s", err, raw)
	}

	dto.Content = strings.TrimSpace(dto.Content)
	dto.Summary = strings.TrimSpace(dto.Summary)
	dto.NextHook = strings.TrimSpace(dto.NextHook)
	if dto.Content == "" || dto.Summary == "" || dto.NextHook == "" {
		_ = db.Model(&model.Chapter{}).Where("id = ?", ch.ID).Update("status", model.ChapterStatusFailed).Error
		return fmt.Errorf("json missing required fields; raw=%s", raw)
	}

	wordCount := utf8.RuneCountInString(dto.Content)

	return db.Model(&model.Chapter{}).
		Where("id = ?", ch.ID).
		Updates(map[string]any{
			"content":    dto.Content,
			"summary":    dto.Summary,
			"next_hook":  dto.NextHook,
			"word_count": wordCount,
			"status":     model.ChapterStatusGenerated,
		}).Error
}

func buildChapterSystemPrompt(novel model.Novel) string {
	var b strings.Builder
	b.WriteString("你是顶尖中文网文大神，擅长长篇连载叙事、伏笔与节奏控制。请严格遵守设定，不要自相矛盾。\n")
	b.WriteString("你必须使用“Show, don't tell（展现而非告知）”的技巧。人物对话要符合其人设，剧情必须包含意料之外的转折（反转）。严禁使用陈词滥调，细节描写要充满画面感（例如五感描写）。\n")
	if strings.TrimSpace(novel.Genre) != "" {
		b.WriteString("\n【题材】\n")
		b.WriteString(strings.TrimSpace(novel.Genre))
		b.WriteString("\n")
	}
	b.WriteString("\n【世界观设定】\n")
	b.WriteString(strings.TrimSpace(novel.WorldSetting))
	b.WriteString("\n")

	if len(novel.Characters) > 0 {
		b.WriteString("\n【角色设定】\n")
		for i, c := range novel.Characters {
			name := strings.TrimSpace(c.Name)
			role := strings.TrimSpace(c.Role)
			profile := strings.TrimSpace(c.Profile)
			if name == "" && profile == "" {
				continue
			}
			b.WriteString(fmt.Sprintf("%d) %s", i+1, name))
			if role != "" {
				b.WriteString("（" + role + "）")
			}
			b.WriteString("\n")
			if profile != "" {
				b.WriteString(profile)
				b.WriteString("\n")
			}
		}
	}

	b.WriteString("\n【输出格式要求】\n")
	b.WriteString("你只能输出一个严格 JSON 对象，不要任何 Markdown/代码块/前言后语。\n")
	b.WriteString("JSON 格式必须为：{\"content\":\"...\",\"summary\":\"...\",\"next_hook\":\"...\"}\n")
	return b.String()
}

func buildChapterUserPrompt(recentRecap string, chapterNumber int, chapterTitle string) string {
	if recentRecap == "" {
		recentRecap = "（这是第一章或暂无前情提要，请直接从设定与本章标题开始写作。）"
	}

	return fmt.Sprintf(strings.TrimSpace(`
近期剧情前情提要（最近三章）：
%s

现在请你续写下一章。
【本章信息】
- 章节号：第 %d 章
- 章节标题：%q

【写作要求】
1) 写出本章完整正文，中文，情节推进清晰，细节丰富，人物行为符合人设，尽量避免重复。
2) 必须出现至少一个“意料之外但合理”的反转/转折，并在结尾留下强悬念。
3) 正文长度建议 1800~3500 字（可根据情节需要上下浮动）。
4) 给出本章 100 字左右的剧情摘要 summary（用于下一章记忆）。
5) 给出 next_hook（下一章悬念/钩子，50 字以内，必须具体，避免空泛）。
6) 必须严格按 JSON 输出：{"content":"...","summary":"...","next_hook":"..."}，三个字段都是字符串。
`), recentRecap, chapterNumber, chapterTitle)
}

func loadRecentRecap(db *gorm.DB, novelID uint, currentNumber int) string {
	if currentNumber <= 1 {
		return ""
	}

	var prevs []model.Chapter
	err := db.
		Where("novel_id = ? AND number < ?", novelID, currentNumber).
		Order("number desc").
		Limit(3).
		Find(&prevs).Error
	if err != nil || len(prevs) == 0 {
		return ""
	}

	// prevs is desc; reverse to chronological order
	for i, j := 0, len(prevs)-1; i < j; i, j = i+1, j-1 {
		prevs[i], prevs[j] = prevs[j], prevs[i]
	}

	var b strings.Builder
	for _, p := range prevs {
		s := strings.TrimSpace(p.Summary)
		if s == "" {
			continue
		}
		b.WriteString(fmt.Sprintf("第%d章提要：%s\n", p.Number, s))
	}

	latest := prevs[len(prevs)-1]
	hook := strings.TrimSpace(latest.NextHook)
	if hook != "" {
		b.WriteString("\n上一章留下的悬念（必须接上）：\n")
		b.WriteString(hook)
		b.WriteString("\n这是上一章留下的悬念，请务必在这一章里接上！\n")
	}

	return strings.TrimSpace(b.String())
}
