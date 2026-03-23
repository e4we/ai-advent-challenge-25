package chunker

import (
	"fmt"
	"strings"

	"ragchat/internal/domain"
)

type FixedChunker struct{}

func (c *FixedChunker) Chunk(doc domain.ParsedDocument, opts ChunkOptions) ([]domain.Chunk, error) {
	text := doc.Content
	if len(text) == 0 {
		return nil, nil
	}

	size := opts.ChunkSize
	if size <= 0 {
		size = 1000
	}
	overlap := opts.Overlap
	if overlap >= size {
		overlap = size / 4
	}

	var chunks []domain.Chunk
	start := 0
	idx := 0

	for start < len(text) {
		end := start + size
		if end >= len(text) {
			end = len(text)
		} else {
			end = findBreak(text, start, end)
		}

		content := strings.TrimSpace(text[start:end])
		if content != "" {
			chunks = append(chunks, domain.Chunk{
				ID:      fmt.Sprintf("chunk-%d", idx),
				Content: content,
				Source: domain.Source{
					ChunkIndex: idx,
				},
			})
			idx++
		}

		if end >= len(text) {
			break
		}

		start = end - overlap
		if start < 0 {
			start = 0
		}
	}

	return chunks, nil
}

func findBreak(text string, start, end int) int {
	searchFrom := start + (end-start)/2
	segment := text[searchFrom:end]

	if i := strings.LastIndex(segment, "\n\n"); i >= 0 {
		return searchFrom + i + 2
	}
	if i := strings.LastIndex(segment, "\n"); i >= 0 {
		return searchFrom + i + 1
	}
	if i := strings.LastIndex(segment, ". "); i >= 0 {
		return searchFrom + i + 2
	}
	if i := strings.LastIndex(segment, " "); i >= 0 {
		return searchFrom + i + 1
	}
	return end
}
