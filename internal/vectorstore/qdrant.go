package vectorstore

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type QdrantStore struct {
	baseURL    string
	httpClient *http.Client
}

func NewQdrantStore(baseURL string, timeout time.Duration) *QdrantStore {
	return &QdrantStore{
		baseURL:    baseURL,
		httpClient: &http.Client{Timeout: timeout},
	}
}

func (q *QdrantStore) CreateCollection(ctx context.Context, name string, dimensions int) error {
	body := map[string]any{
		"vectors": map[string]any{
			"size":     dimensions,
			"distance": "Cosine",
		},
	}

	_, err := q.doRequest(ctx, http.MethodPut, fmt.Sprintf("/collections/%s", name), body)
	return err
}

func (q *QdrantStore) CollectionExists(ctx context.Context, name string) (bool, error) {
	resp, err := q.doRaw(ctx, http.MethodGet, fmt.Sprintf("/collections/%s", name), nil)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return false, nil
	}
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("qdrant: unexpected status %d", resp.StatusCode)
	}
	return true, nil
}

func (q *QdrantStore) Upsert(ctx context.Context, collection string, points []VectorPoint) error {
	type qdrantPoint struct {
		ID      string         `json:"id"`
		Vector  []float32      `json:"vector"`
		Payload map[string]any `json:"payload,omitempty"`
	}

	qdPoints := make([]qdrantPoint, len(points))
	for i, p := range points {
		qdPoints[i] = qdrantPoint{
			ID:      p.ID,
			Vector:  p.Vector,
			Payload: p.Payload,
		}
	}

	body := map[string]any{
		"points": qdPoints,
	}

	_, err := q.doRequest(ctx, http.MethodPut, fmt.Sprintf("/collections/%s/points", collection), body)
	return err
}

func (q *QdrantStore) Search(ctx context.Context, collection string, query SearchQuery) ([]SearchResult, error) {
	body := map[string]any{
		"vector":         query.Vector,
		"limit":          query.Limit,
		"with_payload":   true,
		"score_threshold": query.MinScore,
	}
	if len(query.Filter) > 0 {
		body["filter"] = query.Filter
	}

	respBody, err := q.doRequest(ctx, http.MethodPost, fmt.Sprintf("/collections/%s/points/search", collection), body)
	if err != nil {
		return nil, err
	}

	var result struct {
		Result []struct {
			ID      string         `json:"id"`
			Score   float64        `json:"score"`
			Payload map[string]any `json:"payload"`
		} `json:"result"`
	}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, fmt.Errorf("decoding search response: %w", err)
	}

	results := make([]SearchResult, len(result.Result))
	for i, r := range result.Result {
		results[i] = SearchResult{
			ID:      r.ID,
			Score:   r.Score,
			Payload: r.Payload,
		}
	}
	return results, nil
}

func (q *QdrantStore) Delete(ctx context.Context, collection string, filter PointFilter) error {
	must := make([]map[string]any, 0)
	for key, val := range filter.Conditions {
		must = append(must, map[string]any{
			"key":   key,
			"match": map[string]any{"value": val},
		})
	}

	body := map[string]any{
		"filter": map[string]any{
			"must": must,
		},
	}

	_, err := q.doRequest(ctx, http.MethodPost, fmt.Sprintf("/collections/%s/points/delete", collection), body)
	return err
}

func (q *QdrantStore) doRequest(ctx context.Context, method, path string, body any) ([]byte, error) {
	resp, err := q.doRaw(ctx, method, path, body)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading qdrant response: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("qdrant error (HTTP %d): %s", resp.StatusCode, string(data))
	}

	return data, nil
}

func (q *QdrantStore) doRaw(ctx context.Context, method, path string, body any) (*http.Response, error) {
	var reqBody io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("marshalling qdrant request: %w", err)
		}
		reqBody = bytes.NewReader(data)
	}

	req, err := http.NewRequestWithContext(ctx, method, q.baseURL+path, reqBody)
	if err != nil {
		return nil, fmt.Errorf("creating qdrant request: %w", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	return q.httpClient.Do(req)
}
