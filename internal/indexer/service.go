package indexer

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ragchat/internal/config"
	"ragchat/internal/domain"
	"ragchat/internal/embedding"
	"ragchat/internal/indexer/chunker"
	"ragchat/internal/parser"
	"ragchat/internal/storage"
	"ragchat/internal/vectorstore"

	"github.com/google/uuid"
)

var ragchatNamespace = uuid.MustParse("6ba7b810-9dad-11d1-80b4-00c04fd430c8")

type IndexerService struct {
	registry    *parser.Registry
	embedder    embedding.Embedder
	vectorStore vectorstore.VectorStore
	docRepo     *storage.DocumentRepo
	config      config.ChunkingConfig
	collection  string
	maxFileSize int64
}

type IndexStatus struct {
	TotalDocs     int               `json:"total_docs"`
	TotalChunks   int               `json:"total_chunks"`
	LastIndexedAt time.Time         `json:"last_indexed_at"`
	Formats       map[string]int    `json:"formats"`
}

func NewIndexerService(
	registry *parser.Registry,
	embedder embedding.Embedder,
	vs vectorstore.VectorStore,
	docRepo *storage.DocumentRepo,
	chunkCfg config.ChunkingConfig,
	collection string,
	maxFileSize int64,
) *IndexerService {
	return &IndexerService{
		registry:    registry,
		embedder:    embedder,
		vectorStore: vs,
		docRepo:     docRepo,
		config:      chunkCfg,
		collection:  collection,
		maxFileSize: maxFileSize,
	}
}

func (s *IndexerService) EnsureCollection(ctx context.Context) error {
	exists, err := s.vectorStore.CollectionExists(ctx, s.collection)
	if err != nil {
		return fmt.Errorf("checking collection: %w", err)
	}
	if exists {
		return nil
	}
	dims, err := s.embedder.Dimensions(ctx)
	if err != nil {
		return fmt.Errorf("cannot determine embedding dimensions: %w", err)
	}
	return s.vectorStore.CreateCollection(ctx, s.collection, dims)
}

func (s *IndexerService) IndexFile(ctx context.Context, filePath string) error {
	absPath, err := filepath.Abs(filePath)
	if err != nil {
		return err
	}

	info, err := os.Stat(absPath)
	if err != nil {
		return err
	}

	if s.maxFileSize > 0 && info.Size() > s.maxFileSize {
		return fmt.Errorf("file %s is too large (%d bytes, max %d)", absPath, info.Size(), s.maxFileSize)
	}

	hash, err := fileHash(absPath)
	if err != nil {
		return err
	}

	needsReindex, err := s.docRepo.NeedsReindex(ctx, absPath, hash)
	if err != nil {
		return err
	}
	if !needsReindex {
		return nil
	}

	ext := strings.ToLower(filepath.Ext(absPath))
	p, err := s.registry.Get(ext)
	if err != nil {
		return fmt.Errorf("no parser for %s: %w", ext, err)
	}

	doc, err := p.Parse(ctx, absPath)
	if err != nil {
		return fmt.Errorf("parsing %s: %w", absPath, err)
	}

	strategy := s.config.Strategies[strings.TrimPrefix(ext, ".")]
	c := chunker.NewChunker(strategy)
	opts := chunker.ChunkOptions{
		ChunkSize: s.config.DefaultChunkSize,
		Overlap:   s.config.DefaultOverlap,
	}
	chunks, err := c.Chunk(doc, opts)
	if err != nil {
		return fmt.Errorf("chunking %s: %w", absPath, err)
	}

	if len(chunks) == 0 {
		return nil
	}

	texts := make([]string, len(chunks))
	for i, ch := range chunks {
		texts[i] = ch.Content
	}
	vectors, err := s.embedder.EmbedBatch(ctx, texts)
	if err != nil {
		return fmt.Errorf("embedding %s: %w", absPath, err)
	}

	// Delete old chunks
	if err := s.vectorStore.Delete(ctx, s.collection, vectorstore.PointFilter{
		Conditions: map[string]any{"file_path": absPath},
	}); err != nil {
		return fmt.Errorf("deleting old chunks for %s: %w", absPath, err)
	}

	points := make([]vectorstore.VectorPoint, len(chunks))
	fileName := filepath.Base(absPath)
	format := strings.TrimPrefix(ext, ".")
	for i, ch := range chunks {
		pointID := uuid.NewSHA1(ragchatNamespace, []byte(fmt.Sprintf("%s:%d", absPath, i))).String()
		points[i] = vectorstore.VectorPoint{
			ID:     pointID,
			Vector: vectors[i],
			Payload: map[string]any{
				"chunk_id":     pointID,
				"file_path":    absPath,
				"file_name":    fileName,
				"format":       format,
				"content":      ch.Content,
				"section":      ch.Source.Section,
				"page":         ch.Source.Page,
				"chunk_index":  i,
				"total_chunks": len(chunks),
				"indexed_at":   time.Now().UTC().Format(time.RFC3339),
			},
		}
	}

	if err := s.vectorStore.Upsert(ctx, s.collection, points); err != nil {
		return fmt.Errorf("upserting %s: %w", absPath, err)
	}

	meta := domain.DocumentMeta{
		FilePath:   absPath,
		FileName:   fileName,
		FileHash:   hash,
		FileSize:   info.Size(),
		ChunkCount: len(chunks),
		Format:     format,
		IndexedAt:  time.Now().UTC(),
		ModifiedAt: info.ModTime().UTC(),
	}
	return s.docRepo.Upsert(ctx, meta)
}

func (s *IndexerService) IndexDir(ctx context.Context, dirPath string) error {
	return filepath.Walk(dirPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		if _, pErr := s.registry.Get(ext); pErr != nil {
			return nil // skip unsupported files
		}
		if indexErr := s.IndexFile(ctx, path); indexErr != nil {
			fmt.Fprintf(os.Stderr, "warning: indexing %s: %v\n", path, indexErr)
		}
		return nil
	})
}

func (s *IndexerService) RemoveFile(ctx context.Context, filePath string) error {
	absPath, err := filepath.Abs(filePath)
	if err != nil {
		return err
	}

	if err := s.vectorStore.Delete(ctx, s.collection, vectorstore.PointFilter{
		Conditions: map[string]any{"file_path": absPath},
	}); err != nil {
		return fmt.Errorf("deleting vectors for %s: %w", absPath, err)
	}

	return s.docRepo.Delete(ctx, absPath)
}

func (s *IndexerService) Rebuild(ctx context.Context, dirPath string) error {
	docs, err := s.docRepo.List(ctx)
	if err != nil {
		return err
	}
	for _, doc := range docs {
		if err := s.vectorStore.Delete(ctx, s.collection, vectorstore.PointFilter{
			Conditions: map[string]any{"file_path": doc.FilePath},
		}); err != nil {
			fmt.Fprintf(os.Stderr, "warning: deleting vectors for %s: %v\n", doc.FilePath, err)
		}
		if err := s.docRepo.Delete(ctx, doc.FilePath); err != nil {
			fmt.Fprintf(os.Stderr, "warning: deleting doc record for %s: %v\n", doc.FilePath, err)
		}
	}

	return s.IndexDir(ctx, dirPath)
}

func (s *IndexerService) Status(ctx context.Context) (IndexStatus, error) {
	docs, err := s.docRepo.List(ctx)
	if err != nil {
		return IndexStatus{}, err
	}

	status := IndexStatus{
		TotalDocs: len(docs),
		Formats:   make(map[string]int),
	}

	for _, doc := range docs {
		status.TotalChunks += doc.ChunkCount
		status.Formats[doc.Format]++
		if doc.IndexedAt.After(status.LastIndexedAt) {
			status.LastIndexedAt = doc.IndexedAt
		}
	}

	return status, nil
}

func fileHash(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}
