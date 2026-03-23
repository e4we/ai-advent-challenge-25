package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"ragchat/internal/config"
)

func TestGenerate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req ollamaChatRequest
		json.NewDecoder(r.Body).Decode(&req)

		if req.Model != "test-model" {
			t.Errorf("model = %q, want test-model", req.Model)
		}

		resp := ollamaChatResponse{
			Message:   ollamaChatMsg{Role: "assistant", Content: "Hello!"},
			Done:      true,
			EvalCount: 5,
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	client := NewOllamaLLM(
		config.OllamaConfig{BaseURL: srv.URL, Timeout: 10 * time.Second},
		config.ModelConfig{Name: "test-model", Temperature: 0.5, MaxTokens: 100},
	)

	resp, err := client.Generate(context.Background(), GenerateRequest{
		Messages: []ChatMessage{{Role: "user", Content: "Hi"}},
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if resp.Content != "Hello!" {
		t.Errorf("content = %q, want Hello!", resp.Content)
	}
}

func TestGenerateStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		chunks := []ollamaChatResponse{
			{Message: ollamaChatMsg{Content: "Hel"}, Done: false},
			{Message: ollamaChatMsg{Content: "lo!"}, Done: true},
		}
		for _, c := range chunks {
			data, _ := json.Marshal(c)
			fmt.Fprintf(w, "%s\n", data)
		}
	}))
	defer srv.Close()

	client := NewOllamaLLM(
		config.OllamaConfig{BaseURL: srv.URL, Timeout: 10 * time.Second},
		config.ModelConfig{Name: "test-model"},
	)

	ch, err := client.GenerateStream(context.Background(), GenerateRequest{
		Messages: []ChatMessage{{Role: "user", Content: "Hi"}},
	})
	if err != nil {
		t.Fatalf("GenerateStream: %v", err)
	}

	var content string
	for chunk := range ch {
		if chunk.Err != nil {
			t.Fatalf("stream error: %v", chunk.Err)
		}
		content += chunk.Content
	}
	if content != "Hello!" {
		t.Errorf("streamed content = %q, want Hello!", content)
	}
}

func TestGenerateOllamaDown(t *testing.T) {
	client := NewOllamaLLM(
		config.OllamaConfig{BaseURL: "http://127.0.0.1:1", Timeout: 1 * time.Second},
		config.ModelConfig{Name: "test-model"},
	)

	_, err := client.Generate(context.Background(), GenerateRequest{
		Messages: []ChatMessage{{Role: "user", Content: "Hi"}},
	})
	if err == nil {
		t.Fatal("expected error for unreachable server")
	}
}
