package rag

import (
	"context"
	"fmt"

	"ragchat/internal/domain"
	"ragchat/internal/embedding"
	"ragchat/internal/vectorstore"
)

type Retriever interface {
	Retrieve(ctx context.Context, query string, opts RetrieveOptions) ([]domain.RetrievedChunk, error)
}

type RetrieveOptions struct {
	TopK       int
	MinScore   float64
	FileFilter []string
}

type DefaultRetriever struct {
	embedder       embedding.Embedder
	store          vectorstore.VectorStore
	collectionName string
}

func NewRetriever(embedder embedding.Embedder, store vectorstore.VectorStore, collectionName string) *DefaultRetriever {
	return &DefaultRetriever{
		embedder:       embedder,
		store:          store,
		collectionName: collectionName,
	}
}

func (r *DefaultRetriever) Retrieve(ctx context.Context, query string, opts RetrieveOptions) ([]domain.RetrievedChunk, error) {
	vec, err := r.embedder.Embed(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("embedding query: %w", err)
	}

	searchQuery := vectorstore.SearchQuery{
		Vector:   vec,
		Limit:    opts.TopK,
		MinScore: opts.MinScore,
	}

	if len(opts.FileFilter) > 0 {
		searchQuery.Filter = map[string]any{
			"must": []map[string]any{
				{
					"key":   "file_path",
					"match": map[string]any{"any": opts.FileFilter},
				},
			},
		}
	}

	results, err := r.store.Search(ctx, r.collectionName, searchQuery)
	if err != nil {
		return nil, fmt.Errorf("searching vectors: %w", err)
	}

	chunks := make([]domain.RetrievedChunk, 0, len(results))
	for _, res := range results {
		chunk := domain.RetrievedChunk{
			Content: getString(res.Payload, "content"),
			Score:   res.Score,
			Source: domain.Source{
				FilePath:   getString(res.Payload, "file_path"),
				FileName:   getString(res.Payload, "file_name"),
				Section:    getString(res.Payload, "section"),
				Page:       getInt(res.Payload, "page"),
				ChunkIndex: getInt(res.Payload, "chunk_index"),
			},
		}
		chunks = append(chunks, chunk)
	}

	ranker := &Ranker{MinScore: opts.MinScore, TopK: opts.TopK}
	return ranker.Rerank(chunks), nil
}

func getString(m map[string]any, key string) string {
	if v, ok := m[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func getInt(m map[string]any, key string) int {
	if v, ok := m[key]; ok {
		switch n := v.(type) {
		case float64:
			return int(n)
		case int:
			return n
		}
	}
	return 0
}
