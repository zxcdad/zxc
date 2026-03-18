package config

import (
	"errors"
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	DBPath string

	OpenAIAPIKey  string
	OpenAIBaseURL string
	OpenAIModel   string
}

func Load() (Config, error) {
	// Best-effort load; production environments often provide real env vars.
	_ = godotenv.Load()

	cfg := Config{
		DBPath: os.Getenv("DB_PATH"),

		OpenAIAPIKey:  os.Getenv("OPENAI_API_KEY"),
		OpenAIBaseURL: os.Getenv("OPENAI_BASE_URL"),
		OpenAIModel:   os.Getenv("OPENAI_MODEL"),
	}

	if cfg.DBPath == "" {
		cfg.DBPath = "./data/autonovel.db"
	}

	// Per requirement: BaseURL must be explicitly set to ChatAnywhere.
	if cfg.OpenAIBaseURL == "" {
		cfg.OpenAIBaseURL = "https://api.chatanywhere.tech/v1"
	}
	if cfg.OpenAIModel == "" {
		cfg.OpenAIModel = "gpt-3.5-turbo"
	}

	// Key is required for LLM calls, but DB init can still run without it.
	// Return a typed error so caller can choose to warn instead of fatal.
	if cfg.OpenAIAPIKey == "" {
		return cfg, errors.New("missing OPENAI_API_KEY")
	}

	return cfg, nil
}
