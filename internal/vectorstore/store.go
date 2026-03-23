package vectorstore

import "context"

type VectorStore interface {
	CreateCollection(ctx context.Context, name string, dimensions int) error
	CollectionExists(ctx context.Context, name string) (bool, error)
	Upsert(ctx context.Context, collection string, points []VectorPoint) error
	Search(ctx context.Context, collection string, query SearchQuery) ([]SearchResult, error)
	Delete(ctx context.Context, collection string, filter PointFilter) error
}

type VectorPoint struct {
	ID      string         `json:"id"`
	Vector  []float32      `json:"vector"`
	Payload map[string]any `json:"payload,omitempty"`
}

type SearchQuery struct {
	Vector   []float32      `json:"vector"`
	Limit    int            `json:"limit"`
	MinScore float64        `json:"min_score"`
	Filter   map[string]any `json:"filter,omitempty"`
}

type SearchResult struct {
	ID      string         `json:"id"`
	Score   float64        `json:"score"`
	Payload map[string]any `json:"payload,omitempty"`
}

type PointFilter struct {
	Conditions map[string]any `json:"conditions"`
}
