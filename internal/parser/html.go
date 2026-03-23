package parser

import (
	"bytes"
	"context"
	"os"
	"strings"

	"ragchat/internal/domain"

	"github.com/PuerkitoBio/goquery"
)

type HTMLParser struct{}

func (p *HTMLParser) SupportedExtensions() []string {
	return []string{".html", ".htm"}
}

func (p *HTMLParser) Parse(_ context.Context, filePath string) (domain.ParsedDocument, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return domain.ParsedDocument{}, err
	}
	defer f.Close()

	doc, err := goquery.NewDocumentFromReader(f)
	if err != nil {
		return domain.ParsedDocument{}, err
	}

	// Remove script and style
	doc.Find("script, style, noscript").Remove()

	var sections []domain.Section
	var fullContent bytes.Buffer

	// Extract sections from headings
	var currentTitle string
	var currentLevel int
	var currentContent bytes.Buffer

	flushSection := func() {
		text := strings.TrimSpace(currentContent.String())
		if text == "" && currentTitle == "" {
			return
		}
		sections = append(sections, domain.Section{
			Title:   currentTitle,
			Content: text,
			Level:   currentLevel,
		})
		currentTitle = ""
		currentLevel = 0
		currentContent.Reset()
	}

	doc.Find("body").Children().Each(func(_ int, s *goquery.Selection) {
		node := s.Get(0)
		tagName := strings.ToLower(node.Data)

		switch tagName {
		case "h1", "h2", "h3", "h4", "h5", "h6":
			flushSection()
			currentTitle = strings.TrimSpace(s.Text())
			currentLevel = int(tagName[1] - '0')
		default:
			text := strings.TrimSpace(s.Text())
			if text != "" {
				currentContent.WriteString(text)
				currentContent.WriteByte('\n')
				fullContent.WriteString(text)
				fullContent.WriteByte('\n')
			}
		}
	})

	flushSection()

	if len(sections) == 0 {
		text := strings.TrimSpace(doc.Find("body").Text())
		sections = append(sections, domain.Section{
			Title:   "",
			Content: text,
			Level:   1,
		})
		fullContent.WriteString(text)
	}

	return domain.ParsedDocument{
		Content:  fullContent.String(),
		Sections: sections,
		Metadata: map[string]string{"format": "html"},
	}, nil
}
