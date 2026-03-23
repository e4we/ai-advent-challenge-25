package parser

import (
	"context"
	"os"
	"path/filepath"

	"ragchat/internal/domain"
)

type TextParser struct{}

func (p *TextParser) SupportedExtensions() []string {
	return []string{".txt"}
}

func (p *TextParser) Parse(_ context.Context, filePath string) (domain.ParsedDocument, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return domain.ParsedDocument{}, err
	}

	content := string(data)
	return domain.ParsedDocument{
		Content: content,
		Sections: []domain.Section{
			{
				Title:   filepath.Base(filePath),
				Content: content,
				Level:   1,
			},
		},
		Metadata: map[string]string{
			"format": "txt",
		},
	}, nil
}
