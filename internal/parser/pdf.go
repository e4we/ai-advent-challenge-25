package parser

import (
	"bytes"
	"context"
	"fmt"

	"ragchat/internal/domain"

	"github.com/ledongthuc/pdf"
)

type PDFParser struct{}

func (p *PDFParser) SupportedExtensions() []string {
	return []string{".pdf"}
}

func (p *PDFParser) Parse(_ context.Context, filePath string) (domain.ParsedDocument, error) {
	f, r, err := pdf.Open(filePath)
	if err != nil {
		return domain.ParsedDocument{}, fmt.Errorf("opening pdf: %w", err)
	}
	defer f.Close()

	var fullContent bytes.Buffer
	var sections []domain.Section

	totalPages := r.NumPage()
	for i := 1; i <= totalPages; i++ {
		page := r.Page(i)
		if page.V.IsNull() {
			continue
		}
		text, err := page.GetPlainText(nil)
		if err != nil {
			continue
		}
		fullContent.WriteString(text)
		fullContent.WriteByte('\n')

		sections = append(sections, domain.Section{
			Title:   fmt.Sprintf("Page %d", i),
			Content: text,
			Level:   1,
			Page:    i,
		})
	}

	return domain.ParsedDocument{
		Content:  fullContent.String(),
		Sections: sections,
		Metadata: map[string]string{"format": "pdf", "pages": fmt.Sprintf("%d", totalPages)},
	}, nil
}
