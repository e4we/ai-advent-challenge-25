package parser

import (
	"bytes"
	"context"
	"os"

	"ragchat/internal/domain"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

type MarkdownParser struct{}

func (p *MarkdownParser) SupportedExtensions() []string {
	return []string{".md", ".markdown"}
}

func (p *MarkdownParser) Parse(_ context.Context, filePath string) (domain.ParsedDocument, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return domain.ParsedDocument{}, err
	}

	md := goldmark.New()
	reader := text.NewReader(data)
	doc := md.Parser().Parse(reader)

	var sections []domain.Section
	var currentTitle string
	var currentLevel int
	var currentContent bytes.Buffer

	flushSection := func() {
		if currentTitle != "" || currentContent.Len() > 0 {
			sections = append(sections, domain.Section{
				Title:   currentTitle,
				Content: currentContent.String(),
				Level:   currentLevel,
			})
		}
	}

	ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}

		if heading, ok := n.(*ast.Heading); ok {
			flushSection()
			currentTitle = string(heading.Text(data))
			currentLevel = heading.Level
			currentContent.Reset()
			return ast.WalkSkipChildren, nil
		}

		if n.Kind() == ast.KindParagraph || n.Kind() == ast.KindFencedCodeBlock ||
			n.Kind() == ast.KindCodeBlock || n.Kind() == ast.KindBlockquote ||
			n.Kind() == ast.KindList {
			if n.HasChildren() {
				for c := n.FirstChild(); c != nil; c = c.NextSibling() {
					if t, ok := c.(*ast.Text); ok {
						currentContent.Write(t.Segment.Value(data))
						if t.SoftLineBreak() {
							currentContent.WriteByte('\n')
						}
					}
				}
			}
			lines := n.Lines()
			for i := 0; i < lines.Len(); i++ {
				line := lines.At(i)
				currentContent.Write(line.Value(data))
			}
			if currentContent.Len() > 0 && currentContent.Bytes()[currentContent.Len()-1] != '\n' {
				currentContent.WriteByte('\n')
			}
			return ast.WalkSkipChildren, nil
		}

		return ast.WalkContinue, nil
	})

	flushSection()

	fullContent := string(data)
	return domain.ParsedDocument{
		Content:  fullContent,
		Sections: sections,
		Metadata: map[string]string{"format": "md"},
	}, nil
}
