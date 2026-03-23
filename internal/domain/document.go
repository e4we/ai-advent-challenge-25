package domain

import "time"

type DocumentMeta struct {
	FilePath   string    `json:"file_path"`
	FileName   string    `json:"file_name"`
	FileHash   string    `json:"file_hash"`
	FileSize   int64     `json:"file_size"`
	ChunkCount int       `json:"chunk_count"`
	Format     string    `json:"format"`
	IndexedAt  time.Time `json:"indexed_at"`
	ModifiedAt time.Time `json:"modified_at"`
}

type ParsedDocument struct {
	Content  string            `json:"content"`
	Sections []Section         `json:"sections,omitempty"`
	Metadata map[string]string `json:"metadata,omitempty"`
}

type Section struct {
	Title   string `json:"title"`
	Content string `json:"content"`
	Level   int    `json:"level"`
	Page    int    `json:"page,omitempty"`
}
