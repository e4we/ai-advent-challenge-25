package embedding

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"

	"ragchat/internal/config"
)

type OllamaEmbedder struct {
	baseURL    string
	model      string
	httpClient *http.Client
	batchSize  int

	dims   int
	dimsMu sync.Mutex
}

func NewOllamaEmbedder(cfg config.OllamaConfig, modelName string, batchSize int) *OllamaEmbedder {
	if batchSize <= 0 {
		batchSize = 50
	}
	return &OllamaEmbedder{
		baseURL:    cfg.BaseURL,
		model:      modelName,
		httpClient: &http.Client{Timeout: cfg.Timeout},
		batchSize:  batchSize,
	}
}

type embedRequest struct {
	Model string   `json:"model"`
	Input []string `json:"input"`
}

type embedResponse struct {
	Embeddings [][]float32 `json:"embeddings"`
}

func (e *OllamaEmbedder) Embed(ctx context.Context, text string) ([]float32, error) {
	results, err := e.doEmbed(ctx, []string{text})
	if err != nil {
		return nil, err
	}
	if len(results) == 0 {
		return nil, fmt.Errorf("empty embedding response")
	}
	return results[0], nil
}

func (e *OllamaEmbedder) EmbedBatch(ctx context.Context, texts []string) ([][]float32, error) {
	if len(texts) == 0 {
		return nil, nil
	}

	var all [][]float32
	for i := 0; i < len(texts); i += e.batchSize {
		end := i + e.batchSize
		if end > len(texts) {
			end = len(texts)
		}
		batch, err := e.doEmbed(ctx, texts[i:end])
		if err != nil {
			return nil, fmt.Errorf("batch %d-%d: %w", i, end, err)
		}
		all = append(all, batch...)
	}
	return all, nil
}

func (e *OllamaEmbedder) Dimensions(ctx context.Context) (int, error) {
	e.dimsMu.Lock()
	defer e.dimsMu.Unlock()
	if e.dims > 0 {
		return e.dims, nil
	}
	vec, err := e.Embed(ctx, "dimension probe")
	if err != nil {
		return 0, fmt.Errorf("detecting embedding dimensions: %w", err)
	}
	e.dims = len(vec)
	return e.dims, nil
}

func (e *OllamaEmbedder) doEmbed(ctx context.Context, texts []string) ([][]float32, error) {
	reqBody := embedRequest{
		Model: e.model,
		Input: texts,
	}

	data, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("marshalling embed request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, e.baseURL+"/api/embed", bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("creating embed request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := e.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("cannot connect to Ollama: %v. Make sure Ollama is running (ollama serve)", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		var errResp struct {
			Error string `json:"error"`
		}
		json.Unmarshal(body, &errResp)
		msg := errResp.Error
		if msg == "" {
			msg = string(body)
		}
		if resp.StatusCode == http.StatusNotFound {
			return nil, fmt.Errorf("model %q not found. Try: ollama pull %s", e.model, e.model)
		}
		return nil, fmt.Errorf("ollama embed error (HTTP %d): %s", resp.StatusCode, msg)
	}

	var result embedResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decoding embed response: %w", err)
	}

	return result.Embeddings, nil
}
