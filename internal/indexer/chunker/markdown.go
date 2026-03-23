package chunker

import (
	"fmt"
	"strings"

	"ragchat/internal/domain"
)

type StructuralChunker struct{}

func (c *StructuralChunker) Chunk(doc domain.ParsedDocument, opts ChunkOptions) ([]domain.Chunk, error) {
	if len(doc.Sections) == 0 {
		fixed := &FixedChunker{}
		return fixed.Chunk(doc, opts)
	}

	size := opts.ChunkSize
	if size <= 0 {
		size = 1000
	}
	minSize := size * 30 / 100

	// Merge small sections
	merged := mergeSections(doc.Sections, minSize)

	var chunks []domain.Chunk
	idx := 0

	for _, sec := range merged {
		content := sec.Content
		if sec.Title != "" {
			content = sec.Title + "\n" + content
		}
		content = strings.TrimSpace(content)
		if content == "" {
			continue
		}

		if len(content) <= size {
			chunks = append(chunks, domain.Chunk{
				ID:      fmt.Sprintf("chunk-%d", idx),
				Content: content,
				Source: domain.Source{
					Section:    sec.Title,
					ChunkIndex: idx,
				},
				Metadata: map[string]string{
					"section": sec.Title,
				},
			})
			idx++
		} else {
			// Split large section with FixedChunker
			subDoc := domain.ParsedDocument{Content: content}
			subChunks, err := (&FixedChunker{}).Chunk(subDoc, opts)
			if err != nil {
				return nil, err
			}
			for _, sc := range subChunks {
				sc.ID = fmt.Sprintf("chunk-%d", idx)
				sc.Source.Section = sec.Title
				sc.Source.ChunkIndex = idx
				if sc.Metadata == nil {
					sc.Metadata = map[string]string{}
				}
				sc.Metadata["section"] = sec.Title
				chunks = append(chunks, sc)
				idx++
			}
		}
	}

	return chunks, nil
}

func mergeSections(sections []domain.Section, minSize int) []domain.Section {
	if len(sections) == 0 {
		return nil
	}

	var merged []domain.Section
	current := sections[0]

	for i := 1; i < len(sections); i++ {
		if len(current.Content) < minSize && sections[i].Level >= current.Level {
			current.Content += "\n" + sections[i].Title + "\n" + sections[i].Content
		} else {
			merged = append(merged, current)
			current = sections[i]
		}
	}
	merged = append(merged, current)
	return merged
}
