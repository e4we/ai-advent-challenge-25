package chunker

import "ragchat/internal/domain"

type Chunker interface {
	Chunk(doc domain.ParsedDocument, opts ChunkOptions) ([]domain.Chunk, error)
}

type ChunkOptions struct {
	ChunkSize int
	Overlap   int
}

func NewChunker(strategy string) Chunker {
	switch strategy {
	case "structural":
		return &StructuralChunker{}
	case "page_aware":
		return &PageAwareChunker{}
	default:
		return &FixedChunker{}
	}
}
