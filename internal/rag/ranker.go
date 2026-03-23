package rag

import (
	"sort"

	"ragchat/internal/domain"
)

type Ranker struct {
	MinScore float64
	TopK     int
}

func (r *Ranker) Rerank(chunks []domain.RetrievedChunk) []domain.RetrievedChunk {
	if len(chunks) == 0 {
		return nil
	}

	// Deduplicate adjacent chunks from the same file
	chunks = deduplicateAdjacent(chunks)

	// Filter by min score
	var filtered []domain.RetrievedChunk
	for _, c := range chunks {
		if c.Score >= r.MinScore {
			filtered = append(filtered, c)
		}
	}

	// Sort: by score desc, then by chunk index asc
	sort.Slice(filtered, func(i, j int) bool {
		if filtered[i].Score > filtered[j].Score {
			return true
		}
		if filtered[j].Score > filtered[i].Score {
			return false
		}
		return filtered[i].Source.ChunkIndex < filtered[j].Source.ChunkIndex
	})

	// Limit to topK
	if r.TopK > 0 && len(filtered) > r.TopK {
		filtered = filtered[:r.TopK]
	}

	return filtered
}

func deduplicateAdjacent(chunks []domain.RetrievedChunk) []domain.RetrievedChunk {
	if len(chunks) <= 1 {
		return chunks
	}

	// Sort by (FilePath, ChunkIndex) for deterministic single-pass merge
	sort.Slice(chunks, func(i, j int) bool {
		if chunks[i].Source.FilePath != chunks[j].Source.FilePath {
			return chunks[i].Source.FilePath < chunks[j].Source.FilePath
		}
		return chunks[i].Source.ChunkIndex < chunks[j].Source.ChunkIndex
	})

	var result []domain.RetrievedChunk
	result = append(result, chunks[0])

	for i := 1; i < len(chunks); i++ {
		last := &result[len(result)-1]
		cur := chunks[i]

		// Merge if same file and consecutive chunk index
		if cur.Source.FilePath == last.Source.FilePath &&
			cur.Source.ChunkIndex == last.Source.ChunkIndex+1 {
			last.Content = last.Content + "\n" + cur.Content
			if cur.Score > last.Score {
				last.Score = cur.Score
			}
			continue
		}

		// Skip exact duplicates (same file and chunk index)
		if cur.Source.FilePath == last.Source.FilePath &&
			cur.Source.ChunkIndex == last.Source.ChunkIndex {
			if cur.Score > last.Score {
				last.Score = cur.Score
			}
			continue
		}

		result = append(result, cur)
	}

	return result
}
