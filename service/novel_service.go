package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"autonovel-go/config"
	"autonovel-go/model"

	"github.com/sashabaranov/go-openai"
	"gorm.io/gorm"
)

type novelSetupDTO struct {
	Title        string `json:"title"`
	Genre        string `json:"genre"`
	TargetStyle  string `json:"target_style"`
	WorldSetting string `json:"world_setting"`
	Characters   []struct {
		Name    string `json:"name"`
		Role    string `json:"role"`
		Profile string `json:"profile"`
	} `json:"characters"`
	Outline []struct {
		Number int    `json:"number"`
		Title  string `json:"title"`
	} `json:"outline"`
}

// GenerateNovelSetup generates novel meta, characters and a 10-chapter outline,
// then persists them into SQLite via GORM.
func GenerateNovelSetup(theme string) (*model.Novel, error) {
	theme = strings.TrimSpace(theme)
	if theme == "" {
		return nil, errors.New("theme is empty")
	}

	db, err := config.DB()
	if err != nil {
		return nil, fmt.Errorf("db init failed: %w", err)
	}

	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" || apiKey == "你的key" {
		return nil, errors.New("missing OPENAI_API_KEY")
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

	prompt := buildNovelSetupPrompt(theme)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	resp, err := client.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
		Model: modelName,
		Messages: []openai.ChatCompletionMessage{
			{Role: openai.ChatMessageRoleUser, Content: prompt},
		},
		Temperature: 0.8,
	})
	if err != nil {
		return nil, fmt.Errorf("openai call failed: %w", err)
	}
	if len(resp.Choices) == 0 {
		return nil, errors.New("openai returned empty choices")
	}

	raw := strings.TrimSpace(resp.Choices[0].Message.Content)
	raw = trimCodeFences(raw)

	var dto novelSetupDTO
	if err := json.Unmarshal([]byte(raw), &dto); err != nil {
		return nil, fmt.Errorf("invalid json from model: %w; raw=%s", err, raw)
	}

	if dto.Title == "" || dto.WorldSetting == "" || len(dto.Characters) == 0 || len(dto.Outline) == 0 {
		return nil, fmt.Errorf("json missing required fields; raw=%s", raw)
	}

	outlineJSONBytes, _ := json.Marshal(dto.Outline)

	var created model.Novel
	err = db.Transaction(func(tx *gorm.DB) error {
		novel := model.Novel{
			Title:        dto.Title,
			Genre:        dto.Genre,
			TargetStyle:  dto.TargetStyle,
			WorldSetting: dto.WorldSetting,
			OutlineJSON:  string(outlineJSONBytes),
			Status:       model.NovelStatusDraft,
		}
		if err := tx.Create(&novel).Error; err != nil {
			return err
		}

		for _, c := range dto.Characters {
			if strings.TrimSpace(c.Name) == "" {
				continue
			}
			char := model.Character{
				NovelID: novel.ID,
				Name:    strings.TrimSpace(c.Name),
				Role:    strings.TrimSpace(c.Role),
				Profile: strings.TrimSpace(c.Profile),
			}
			if err := tx.Create(&char).Error; err != nil {
				return err
			}
		}

		for _, ch := range dto.Outline {
			if ch.Number <= 0 || strings.TrimSpace(ch.Title) == "" {
				continue
			}
			chapter := model.Chapter{
				NovelID: novel.ID,
				Number:  ch.Number,
				Title:   strings.TrimSpace(ch.Title),
				Status:  model.ChapterStatusPending,
			}
			if err := tx.Create(&chapter).Error; err != nil {
				return err
			}
		}

		if err := tx.Preload("Characters").Preload("Chapters").
			First(&created, novel.ID).Error; err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return &created, nil
}

func buildNovelSetupPrompt(theme string) string {
	return fmt.Sprintf(strings.TrimSpace(`
你是资深中文网文策划与世界观设计师。请基于以下主题生成一部小说的“开局设定”。

主题：%q

【输出要求（非常重要）】
1) 你只能输出一个 JSON 对象，不要输出任何解释、前言后语、Markdown、代码块标记。
2) JSON 必须能被 Go 的 encoding/json 直接解析（双引号、逗号等严格合法）。
3) 字段必须完整，且不要额外字段。

【JSON 结构（必须严格一致）】
{
  "title": "书名",
  "genre": "分类/题材（如：科幻/赛博朋克/都市异能）",
  "target_style": "目标受众与风格（如：热血爽文/悬疑推理/治愈向）",
  "world_setting": "详细世界观设定（至少 300 字）",
  "characters": [
    {"name":"角色名1","role":"定位（主角/女主/反派/导师等）","profile":"人设（至少 120 字）"},
    {"name":"角色名2","role":"...","profile":"..."},
    {"name":"角色名3","role":"...","profile":"..."}
  ],
  "outline": [
    {"number":1,"title":"第1章小标题"},
    {"number":2,"title":"第2章小标题"},
    {"number":3,"title":"第3章小标题"},
    {"number":4,"title":"第4章小标题"},
    {"number":5,"title":"第5章小标题"},
    {"number":6,"title":"第6章小标题"},
    {"number":7,"title":"第7章小标题"},
    {"number":8,"title":"第8章小标题"},
    {"number":9,"title":"第9章小标题"},
    {"number":10,"title":"第10章小标题"}
  ]
}
`), theme)
}

func trimCodeFences(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	return strings.TrimSpace(s)
}

type outlineExtendDTO struct {
	Number  int    `json:"number"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
}

func ExtendNovelOutline(novelID uint) error {
	db, err := config.DB()
	if err != nil {
		return fmt.Errorf("db init failed: %w", err)
	}

	var novel model.Novel
	if err := db.First(&novel, novelID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("novel not found: %d", novelID)
		}
		return err
	}

	// last 5 chapters recap
	var lastChapters []model.Chapter
	if err := db.Where("novel_id = ?", novelID).
		Order("number desc").
		Limit(5).
		Find(&lastChapters).Error; err != nil {
		return err
	}
	// reverse to chronological
	for i, j := 0, len(lastChapters)-1; i < j; i, j = i+1, j-1 {
		lastChapters[i], lastChapters[j] = lastChapters[j], lastChapters[i]
	}

	var recap strings.Builder
	for _, ch := range lastChapters {
		line := strings.TrimSpace(ch.Summary)
		if line == "" {
			line = "（暂无摘要）"
		}
		recap.WriteString(fmt.Sprintf("第%d章《%s》：%s\n", ch.Number, strings.TrimSpace(ch.Title), line))
	}
	recapText := strings.TrimSpace(recap.String())

	var lastNumber int
	if err := db.Model(&model.Chapter{}).Where("novel_id = ?", novelID).Select("COALESCE(MAX(number), 0)").Scan(&lastNumber).Error; err != nil {
		return err
	}
	startNum := lastNumber + 1
	endNum := lastNumber + 10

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

	prompt := fmt.Sprintf(strings.TrimSpace(`
你是顶级网文策划。请根据以下信息，往下续写新的章节大纲。

【世界观设定】
%s

【近期前情提要（最后5章）】
%s

【任务】
从第 %d 章到第 %d 章，续写 10 章“简要大纲”，每章输出：章节号 number、章节标题 title、章节摘要 summary（1~2句，突出冲突与推进）。

【输出格式（非常重要）】
你只能输出一个严格 JSON 数组，不要 Markdown、不要前言后语。
数组格式必须为：
[{"number":%d,"title":"xxx","summary":"xxx"}]
`), strings.TrimSpace(novel.WorldSetting), recapText, startNum, endNum, startNum)

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	resp, err := client.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
		Model: modelName,
		Messages: []openai.ChatCompletionMessage{
			{Role: openai.ChatMessageRoleUser, Content: prompt},
		},
		Temperature:     0.85,
		PresencePenalty: 0.6,
	})
	if err != nil {
		return fmt.Errorf("openai call failed: %w", err)
	}
	if len(resp.Choices) == 0 {
		return errors.New("openai returned empty choices")
	}

	raw := trimCodeFences(strings.TrimSpace(resp.Choices[0].Message.Content))
	var items []outlineExtendDTO
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		return fmt.Errorf("invalid json from model: %w; raw=%s", err, raw)
	}
	if len(items) == 0 {
		return fmt.Errorf("empty outline array; raw=%s", raw)
	}

	chapters := make([]model.Chapter, 0, 10)
	nextNum := startNum
	for _, it := range items {
		title := strings.TrimSpace(it.Title)
		sum := strings.TrimSpace(it.Summary)
		num := it.Number
		if num <= 0 {
			num = nextNum
		}
		if title == "" {
			continue
		}
		chapters = append(chapters, model.Chapter{
			NovelID: novelID,
			Number:  num,
			Title:   title,
			Summary: sum, // outline 阶段先放简述，后续生成正文会覆盖为“剧情摘要”
			Status:  model.ChapterStatusPending,
		})
		nextNum++
		if len(chapters) >= 10 {
			break
		}
	}
	if len(chapters) == 0 {
		return fmt.Errorf("no valid chapters parsed; raw=%s", raw)
	}

	return db.Create(&chapters).Error
}
