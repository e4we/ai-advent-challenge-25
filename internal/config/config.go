package config

import (
	"errors"
	"fmt"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Ollama    OllamaConfig    `yaml:"ollama"`
	Qdrant    QdrantConfig    `yaml:"qdrant"`
	Models    ModelsConfig    `yaml:"models"`
	RAG       RAGConfig       `yaml:"rag"`
	Chunking  ChunkingConfig  `yaml:"chunking"`
	Indexer   IndexerConfig   `yaml:"indexer"`
	Storage   StorageConfig   `yaml:"storage"`
	History   HistoryConfig   `yaml:"history"`
	TaskState TaskStateConfig `yaml:"task_state"`
	Logging   LoggingConfig   `yaml:"logging"`
}

type QdrantConfig struct {
	BaseURL string        `yaml:"base_url"`
	Timeout time.Duration `yaml:"timeout"`
}

type OllamaConfig struct {
	BaseURL string        `yaml:"base_url"`
	Timeout time.Duration `yaml:"timeout"`
}

type ModelsConfig struct {
	Chat          ModelConfig `yaml:"chat"`
	Embedding     ModelConfig `yaml:"embedding"`
	TaskExtractor ModelConfig `yaml:"task_extractor"`
}

type ModelConfig struct {
	Name        string  `yaml:"name"`
	Temperature float64 `yaml:"temperature"`
	MaxTokens   int     `yaml:"max_tokens"`
}

type RAGConfig struct {
	CollectionName string  `yaml:"collection_name"`
	TopK           int     `yaml:"top_k"`
	MinScore       float64 `yaml:"min_score"`
}

type ChunkingConfig struct {
	DefaultChunkSize int               `yaml:"default_chunk_size"`
	DefaultOverlap   int               `yaml:"default_overlap"`
	Strategies       map[string]string `yaml:"strategies"`
}

type IndexerConfig struct {
	WatchDir    string `yaml:"watch_dir"`
	AutoWatch   bool   `yaml:"auto_watch"`
	BatchSize   int    `yaml:"batch_size"`
	MaxFileSize int64  `yaml:"max_file_size"`
}

type StorageConfig struct {
	SQLitePath string `yaml:"sqlite_path"`
}

type HistoryConfig struct {
	MaxMessagesInPrompt int `yaml:"max_messages_in_prompt"`
}

type TaskStateConfig struct {
	UpdateInterval int `yaml:"update_interval"`
}

type LoggingConfig struct {
	Level  string `yaml:"level"`
	Format string `yaml:"format"`
}

func defaults() *Config {
	return &Config{
		Ollama: OllamaConfig{
			BaseURL: "http://localhost:11434",
			Timeout: 120 * time.Second,
		},
		Qdrant: QdrantConfig{
			BaseURL: "http://localhost:6333",
			Timeout: 30 * time.Second,
		},
		Models: ModelsConfig{
			Chat:          ModelConfig{Name: "llama3.1:8b", Temperature: 0.7, MaxTokens: 2048},
			Embedding:     ModelConfig{Name: "nomic-embed-text"},
			TaskExtractor: ModelConfig{Name: "llama3.1:8b", Temperature: 0.1},
		},
		RAG: RAGConfig{
			CollectionName: "documents",
			TopK:           5,
			MinScore:       0.3,
		},
		Chunking: ChunkingConfig{
			DefaultChunkSize: 1000,
			DefaultOverlap:   200,
			Strategies: map[string]string{
				"md": "structural", "txt": "fixed", "pdf": "page_aware",
				"docx": "structural", "html": "structural",
			},
		},
		Indexer: IndexerConfig{
			WatchDir:    "rag-index-src",
			AutoWatch:   true,
			BatchSize:   50,
			MaxFileSize: 50 * 1024 * 1024,
		},
		Storage: StorageConfig{
			SQLitePath: "ragchat.db",
		},
		History: HistoryConfig{
			MaxMessagesInPrompt: 10,
		},
		TaskState: TaskStateConfig{
			UpdateInterval: 3,
		},
		Logging: LoggingConfig{
			Level:  "info",
			Format: "text",
		},
	}
}

func Load(path string) (*Config, error) {
	cfg := defaults()

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading config %s: %w", path, err)
	}

	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parsing config %s: %w", path, err)
	}

	cfg.applyEnvOverrides()

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("validating config: %w", err)
	}

	return cfg, nil
}

func (c *Config) Validate() error {
	var errs []error

	if c.Ollama.BaseURL == "" {
		errs = append(errs, errors.New("ollama.base_url is required"))
	}
	if c.Qdrant.BaseURL == "" {
		errs = append(errs, errors.New("qdrant.base_url is required"))
	}
	if c.Models.Chat.Name == "" {
		errs = append(errs, errors.New("models.chat.name is required"))
	}
	if c.Models.Embedding.Name == "" {
		errs = append(errs, errors.New("models.embedding.name is required"))
	}
	if c.RAG.CollectionName == "" {
		errs = append(errs, errors.New("rag.collection_name is required"))
	}
	if c.RAG.TopK <= 0 {
		errs = append(errs, errors.New("rag.top_k must be positive"))
	}
	if c.Chunking.DefaultChunkSize <= 0 {
		errs = append(errs, errors.New("chunking.default_chunk_size must be positive"))
	}
	if c.Storage.SQLitePath == "" {
		errs = append(errs, errors.New("storage.sqlite_path is required"))
	}
	if c.History.MaxMessagesInPrompt <= 0 {
		errs = append(errs, errors.New("history.max_messages_in_prompt must be positive"))
	}
	if c.TaskState.UpdateInterval <= 0 {
		errs = append(errs, errors.New("task_state.update_interval must be positive"))
	}

	return errors.Join(errs...)
}

func (c *Config) applyEnvOverrides() {
	if v := os.Getenv("RAGCHAT_OLLAMA_URL"); v != "" {
		c.Ollama.BaseURL = v
	}
	if v := os.Getenv("RAGCHAT_QDRANT_URL"); v != "" {
		c.Qdrant.BaseURL = v
	}
	if v := os.Getenv("RAGCHAT_SQLITE_PATH"); v != "" {
		c.Storage.SQLitePath = v
	}
	if v := os.Getenv("RAGCHAT_WATCH_DIR"); v != "" {
		c.Indexer.WatchDir = v
	}
}
