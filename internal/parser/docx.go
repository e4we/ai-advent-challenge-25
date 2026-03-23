package parser

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"strings"

	"ragchat/internal/domain"
)

type DOCXParser struct{}

func (p *DOCXParser) SupportedExtensions() []string {
	return []string{".docx"}
}

func (p *DOCXParser) Parse(_ context.Context, filePath string) (domain.ParsedDocument, error) {
	r, err := zip.OpenReader(filePath)
	if err != nil {
		return domain.ParsedDocument{}, fmt.Errorf("opening docx: %w", err)
	}
	defer r.Close()

	var docFile io.ReadCloser
	for _, f := range r.File {
		if f.Name == "word/document.xml" {
			docFile, err = f.Open()
			if err != nil {
				return domain.ParsedDocument{}, fmt.Errorf("opening document.xml: %w", err)
			}
			break
		}
	}
	if docFile == nil {
		return domain.ParsedDocument{}, fmt.Errorf("document.xml not found in docx")
	}
	defer docFile.Close()

	sections, fullContent, err := parseDocumentXML(docFile)
	if err != nil {
		return domain.ParsedDocument{}, err
	}

	return domain.ParsedDocument{
		Content:  fullContent,
		Sections: sections,
		Metadata: map[string]string{"format": "docx"},
	}, nil
}

func parseDocumentXML(r io.Reader) ([]domain.Section, string, error) {
	decoder := xml.NewDecoder(r)
	var sections []domain.Section
	var fullContent bytes.Buffer

	var currentText bytes.Buffer
	var currentTitle string
	var currentLevel int
	var inParagraph bool
	var paragraphStyle string
	var inRun bool

	flushSection := func() {
		text := strings.TrimSpace(currentText.String())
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
		currentText.Reset()
	}

	for {
		tok, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, "", fmt.Errorf("parsing docx xml: %w", err)
		}

		switch t := tok.(type) {
		case xml.StartElement:
			localName := t.Name.Local
			switch localName {
			case "p":
				inParagraph = true
				paragraphStyle = ""
			case "pStyle":
				if inParagraph {
					for _, attr := range t.Attr {
						if attr.Name.Local == "val" {
							paragraphStyle = attr.Value
						}
					}
				}
			case "r":
				inRun = true
			}
		case xml.EndElement:
			localName := t.Name.Local
			switch localName {
			case "p":
				if inParagraph {
					text := strings.TrimSpace(currentText.String())
					isHeading := strings.HasPrefix(paragraphStyle, "Heading") ||
						strings.HasPrefix(paragraphStyle, "heading")

					if isHeading && text != "" {
						flushSection()
						currentTitle = text
						currentLevel = headingLevel(paragraphStyle)
						currentText.Reset()
					} else if text != "" {
						fullContent.WriteString(text)
						fullContent.WriteByte('\n')
					}
				}
				inParagraph = false
			case "r":
				inRun = false
			}
		case xml.CharData:
			if inRun && inParagraph {
				currentText.Write(t)
			}
		}
	}

	flushSection()

	if len(sections) == 0 {
		sections = append(sections, domain.Section{
			Title:   "",
			Content: fullContent.String(),
			Level:   1,
		})
	}

	return sections, fullContent.String(), nil
}

func headingLevel(style string) int {
	style = strings.ToLower(style)
	for i := 1; i <= 6; i++ {
		if strings.Contains(style, fmt.Sprintf("%d", i)) {
			return i
		}
	}
	return 1
}
