package storage

import (
	"context"
	"database/sql"
	"fmt"

	"ragchat/internal/domain"
)

type DocumentRepo struct {
	db *sql.DB
}

func NewDocumentRepo(db *sql.DB) *DocumentRepo {
	return &DocumentRepo{db: db}
}

func (r *DocumentRepo) Upsert(ctx context.Context, doc domain.DocumentMeta) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT OR REPLACE INTO documents (file_path, file_name, file_hash, file_size, chunk_count, format, indexed_at, modified_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		doc.FilePath, doc.FileName, doc.FileHash, doc.FileSize,
		doc.ChunkCount, doc.Format, doc.IndexedAt, doc.ModifiedAt,
	)
	return err
}

func (r *DocumentRepo) Get(ctx context.Context, filePath string) (domain.DocumentMeta, error) {
	var doc domain.DocumentMeta
	err := r.db.QueryRowContext(ctx, `
		SELECT file_path, file_name, file_hash, file_size, chunk_count, format, indexed_at, modified_at
		FROM documents WHERE file_path = ?`, filePath,
	).Scan(&doc.FilePath, &doc.FileName, &doc.FileHash, &doc.FileSize,
		&doc.ChunkCount, &doc.Format, &doc.IndexedAt, &doc.ModifiedAt)
	if err == sql.ErrNoRows {
		return doc, fmt.Errorf("document not found: %s", filePath)
	}
	return doc, err
}

func (r *DocumentRepo) List(ctx context.Context) ([]domain.DocumentMeta, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT file_path, file_name, file_hash, file_size, chunk_count, format, indexed_at, modified_at
		FROM documents ORDER BY indexed_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var docs []domain.DocumentMeta
	for rows.Next() {
		var doc domain.DocumentMeta
		if err := rows.Scan(&doc.FilePath, &doc.FileName, &doc.FileHash, &doc.FileSize,
			&doc.ChunkCount, &doc.Format, &doc.IndexedAt, &doc.ModifiedAt); err != nil {
			return nil, err
		}
		docs = append(docs, doc)
	}
	return docs, rows.Err()
}

func (r *DocumentRepo) Delete(ctx context.Context, filePath string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM documents WHERE file_path = ?`, filePath)
	return err
}

func (r *DocumentRepo) NeedsReindex(ctx context.Context, filePath string, hash string) (bool, error) {
	var existingHash string
	err := r.db.QueryRowContext(ctx, `SELECT file_hash FROM documents WHERE file_path = ?`, filePath).Scan(&existingHash)
	if err == sql.ErrNoRows {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	return existingHash != hash, nil
}
