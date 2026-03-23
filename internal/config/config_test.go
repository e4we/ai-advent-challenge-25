package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadValid(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	os.WriteFile(path, []byte(`
ollama:
  base_url: "http://localhost:11434"
  timeout: 60s
models:
  chat:
    name: "llama3.1:8b"
  embedding:
    name: "nomic-embed-text"
`), 0644)

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Ollama.BaseURL != "http://localhost:11434" {
		t.Errorf("base_url = %q, want http://localhost:11434", cfg.Ollama.BaseURL)
	}
	if cfg.Models.Chat.Name != "llama3.1:8b" {
		t.Errorf("chat model = %q, want llama3.1:8b", cfg.Models.Chat.Name)
	}
	// defaults should be applied
	if cfg.RAG.TopK != 5 {
		t.Errorf("top_k = %d, want 5", cfg.RAG.TopK)
	}
	if cfg.Storage.SQLitePath != "ragchat.db" {
		t.Errorf("sqlite_path = %q, want ragchat.db", cfg.Storage.SQLitePath)
	}
}

func TestLoadMissing(t *testing.T) {
	_, err := Load("/nonexistent/config.yaml")
	if err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestValidateErrors(t *testing.T) {
	cfg := &Config{} // all zero values
	err := cfg.Validate()
	if err == nil {
		t.Fatal("expected validation errors")
	}
}

func TestEnvOverrides(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	os.WriteFile(path, []byte(`
ollama:
  base_url: "http://localhost:11434"
models:
  chat:
    name: "llama3.1:8b"
  embedding:
    name: "nomic-embed-text"
`), 0644)

	t.Setenv("RAGCHAT_OLLAMA_URL", "http://custom-ollama:11434")
	t.Setenv("RAGCHAT_QDRANT_URL", "http://custom-qdrant:6333")
	t.Setenv("RAGCHAT_SQLITE_PATH", "/tmp/test.db")
	t.Setenv("RAGCHAT_WATCH_DIR", "/tmp/docs")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Ollama.BaseURL != "http://custom-ollama:11434" {
		t.Errorf("ollama base_url = %q, want http://custom-ollama:11434", cfg.Ollama.BaseURL)
	}
	if cfg.Qdrant.BaseURL != "http://custom-qdrant:6333" {
		t.Errorf("qdrant base_url = %q, want http://custom-qdrant:6333", cfg.Qdrant.BaseURL)
	}
	if cfg.Storage.SQLitePath != "/tmp/test.db" {
		t.Errorf("sqlite_path = %q, want /tmp/test.db", cfg.Storage.SQLitePath)
	}
	if cfg.Indexer.WatchDir != "/tmp/docs" {
		t.Errorf("watch_dir = %q, want /tmp/docs", cfg.Indexer.WatchDir)
	}
}

func TestQdrantDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	os.WriteFile(path, []byte(`
ollama:
  base_url: "http://localhost:11434"
models:
  chat:
    name: "llama3.1:8b"
  embedding:
    name: "nomic-embed-text"
`), 0644)

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Qdrant.BaseURL != "http://localhost:6333" {
		t.Errorf("qdrant base_url = %q, want http://localhost:6333", cfg.Qdrant.BaseURL)
	}
	if cfg.Qdrant.Timeout != 30*1000000000 { // 30s in nanoseconds
		t.Errorf("qdrant timeout = %v, want 30s", cfg.Qdrant.Timeout)
	}
}

func TestMaxFileSizeDefault(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	os.WriteFile(path, []byte(`
ollama:
  base_url: "http://localhost:11434"
models:
  chat:
    name: "llama3.1:8b"
  embedding:
    name: "nomic-embed-text"
`), 0644)

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Indexer.MaxFileSize != 50*1024*1024 {
		t.Errorf("max_file_size = %d, want %d", cfg.Indexer.MaxFileSize, 50*1024*1024)
	}
}
