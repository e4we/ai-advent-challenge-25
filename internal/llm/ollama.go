package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"ragchat/internal/config"
)

type OllamaLLM struct {
	baseURL    string
	model      string
	httpClient *http.Client
	temperature float64
	maxTokens  int
}

func NewOllamaLLM(cfg config.OllamaConfig, modelCfg config.ModelConfig) *OllamaLLM {
	return &OllamaLLM{
		baseURL:     cfg.BaseURL,
		model:       modelCfg.Name,
		temperature: modelCfg.Temperature,
		maxTokens:   modelCfg.MaxTokens,
		httpClient:  &http.Client{Timeout: cfg.Timeout},
	}
}

type ollamaChatRequest struct {
	Model    string            `json:"model"`
	Messages []ollamaChatMsg   `json:"messages"`
	Stream   bool              `json:"stream"`
	Options  ollamaChatOptions `json:"options,omitempty"`
}

type ollamaChatMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ollamaChatOptions struct {
	Temperature float64 `json:"temperature,omitempty"`
	NumPredict  int     `json:"num_predict,omitempty"`
}

type ollamaChatResponse struct {
	Message         ollamaChatMsg `json:"message"`
	Done            bool          `json:"done"`
	EvalCount       int           `json:"eval_count"`
	PromptEvalCount int           `json:"prompt_eval_count"`
}

func (o *OllamaLLM) Generate(ctx context.Context, req GenerateRequest) (GenerateResponse, error) {
	msgs := o.buildMessages(req)
	body := ollamaChatRequest{
		Model:    o.resolveModel(req.Model),
		Messages: msgs,
		Stream:   false,
		Options:  o.buildOptions(req),
	}

	var resp ollamaChatResponse
	if err := o.doWithRetry(ctx, body, &resp); err != nil {
		return GenerateResponse{}, err
	}

	return GenerateResponse{
		Content:    resp.Message.Content,
		TokensUsed: resp.EvalCount + resp.PromptEvalCount,
	}, nil
}

func (o *OllamaLLM) GenerateStream(ctx context.Context, req GenerateRequest) (<-chan StreamChunk, error) {
	msgs := o.buildMessages(req)
	body := ollamaChatRequest{
		Model:    o.resolveModel(req.Model),
		Messages: msgs,
		Stream:   true,
		Options:  o.buildOptions(req),
	}

	data, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("marshalling request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, o.baseURL+"/api/chat", bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	// Use a client with ResponseHeaderTimeout for streaming — limits waiting for first byte
	// but does not interrupt long-running streaming. Context cancellation handles overall timeout.
	streamClient := &http.Client{
		Transport: &http.Transport{
			ResponseHeaderTimeout: 30 * time.Second,
		},
	}
	resp, err := streamClient.Do(httpReq)
	if err != nil {
		return nil, wrapOllamaError(err)
	}

	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close()
		return nil, readOllamaHTTPError(resp)
	}

	ch := make(chan StreamChunk, 16)
	go func() {
		defer close(ch)
		defer resp.Body.Close()

		scanner := bufio.NewScanner(resp.Body)
		for scanner.Scan() {
			line := scanner.Bytes()
			if len(line) == 0 {
				continue
			}
			var chunk ollamaChatResponse
			if err := json.Unmarshal(line, &chunk); err != nil {
				ch <- StreamChunk{Err: fmt.Errorf("parsing stream chunk: %w", err)}
				return
			}
			ch <- StreamChunk{
				Content: chunk.Message.Content,
				Done:    chunk.Done,
			}
			if chunk.Done {
				return
			}
		}
		if err := scanner.Err(); err != nil {
			ch <- StreamChunk{Err: fmt.Errorf("reading stream: %w", err)}
		}
	}()

	return ch, nil
}

func (o *OllamaLLM) buildMessages(req GenerateRequest) []ollamaChatMsg {
	var msgs []ollamaChatMsg
	if req.System != "" {
		msgs = append(msgs, ollamaChatMsg{Role: "system", Content: req.System})
	}
	for _, m := range req.Messages {
		msgs = append(msgs, ollamaChatMsg{Role: m.Role, Content: m.Content})
	}
	return msgs
}

func (o *OllamaLLM) buildOptions(req GenerateRequest) ollamaChatOptions {
	temp := o.temperature
	if req.Temperature > 0 {
		temp = req.Temperature
	}
	maxTok := o.maxTokens
	if req.MaxTokens > 0 {
		maxTok = req.MaxTokens
	}
	return ollamaChatOptions{
		Temperature: temp,
		NumPredict:  maxTok,
	}
}

func (o *OllamaLLM) resolveModel(model string) string {
	if model != "" {
		return model
	}
	return o.model
}

func (o *OllamaLLM) doWithRetry(ctx context.Context, body any, result any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("marshalling request: %w", err)
	}

	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			delay := time.Duration(1<<uint(attempt-1)) * time.Second
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(delay):
			}
		}

		httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, o.baseURL+"/api/chat", bytes.NewReader(data))
		if err != nil {
			return fmt.Errorf("creating request: %w", err)
		}
		httpReq.Header.Set("Content-Type", "application/json")

		resp, err := o.httpClient.Do(httpReq)
		if err != nil {
			lastErr = wrapOllamaError(err)
			continue
		}

		if resp.StatusCode != http.StatusOK {
			lastErr = readOllamaHTTPError(resp)
			resp.Body.Close()
			if resp.StatusCode >= 500 {
				continue
			}
			return lastErr
		}

		defer resp.Body.Close()
		if err := json.NewDecoder(resp.Body).Decode(result); err != nil {
			return fmt.Errorf("decoding response: %w", err)
		}
		return nil
	}
	return fmt.Errorf("after 3 retries: %w", lastErr)
}

func wrapOllamaError(err error) error {
	return &OllamaError{
		Message: fmt.Sprintf("cannot connect to Ollama: %v. Make sure Ollama is running (ollama serve)", err),
	}
}

func readOllamaHTTPError(resp *http.Response) error {
	body, _ := io.ReadAll(resp.Body)
	var errResp struct {
		Error string `json:"error"`
	}
	json.Unmarshal(body, &errResp)

	msg := errResp.Error
	if msg == "" {
		msg = string(body)
	}

	oErr := &OllamaError{
		Code:    resp.StatusCode,
		Message: msg,
	}

	if resp.StatusCode == http.StatusNotFound {
		oErr.Message = fmt.Sprintf("model not found: %s. Try: ollama pull <model>", msg)
	}

	return oErr
}
