package parser

import "fmt"

type Registry struct {
	parsers map[string]Parser
}

func NewRegistry() *Registry {
	r := &Registry{parsers: make(map[string]Parser)}

	all := []Parser{
		&TextParser{},
		&MarkdownParser{},
		&PDFParser{},
		&DOCXParser{},
		&HTMLParser{},
	}

	for _, p := range all {
		for _, ext := range p.SupportedExtensions() {
			r.parsers[ext] = p
		}
	}

	return r
}

func (r *Registry) Get(ext string) (Parser, error) {
	p, ok := r.parsers[ext]
	if !ok {
		return nil, fmt.Errorf("no parser for extension %q", ext)
	}
	return p, nil
}
