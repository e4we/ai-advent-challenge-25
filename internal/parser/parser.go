package parser

import (
	"context"

	"ragchat/internal/domain"
)

type Parser interface {
	Parse(ctx context.Context, filePath string) (domain.ParsedDocument, error)
	SupportedExtensions() []string
}
