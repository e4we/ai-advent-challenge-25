package domain

type Chunk struct {
	ID        string            `json:"id"`
	Content   string            `json:"content"`
	Embedding []float32         `json:"embedding,omitempty"`
	Source    Source             `json:"source"`
	Metadata  map[string]string `json:"metadata,omitempty"`
}

type Source struct {
	FilePath   string `json:"file_path"`
	FileName   string `json:"file_name"`
	Section    string `json:"section,omitempty"`
	Page       int    `json:"page,omitempty"`
	ChunkIndex int    `json:"chunk_index"`
}

type RetrievedChunk struct {
	Content string  `json:"content"`
	Source  Source   `json:"source"`
	Score   float64 `json:"score"`
}
