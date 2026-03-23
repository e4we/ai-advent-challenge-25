package chunker

import (
	"fmt"
	"strings"

	"ragchat/internal/domain"
)

type PageAwareChunker struct{}

func (c *PageAwareChunker) Chunk(doc domain.ParsedDocument, opts ChunkOptions) ([]domain.Chunk, error) {
	if len(doc.Sections) == 0 {
		fixed := &FixedChunker{}
		return fixed.Chunk(doc, opts)
	}

	size := opts.ChunkSize
	if size <= 0 {
		size = 1000
	}

	var chunks []domain.Chunk
	idx := 0

	for _, sec := range doc.Sections {
		content := strings.TrimSpace(sec.Content)
		if content == "" {
			continue
		}

		if len(content) <= size {
			chunks = append(chunks, domain.Chunk{
				ID:      fmt.Sprintf("chunk-%d", idx),
				Content: content,
				Source: domain.Source{
					Page:       sec.Page,
					ChunkIndex: idx,
				},
			})
			idx++
		} else {
			subDoc := domain.ParsedDocument{Content: content}
			subChunks, err := (&FixedChunker{}).Chunk(subDoc, opts)
			if err != nil {
				return nil, err
			}
			for _, sc := range subChunks {
				sc.ID = fmt.Sprintf("chunk-%d", idx)
				sc.Source.Page = sec.Page
				sc.Source.ChunkIndex = idx
				chunks = append(chunks, sc)
				idx++
			}
		}
	}

	return chunks, nil
}
