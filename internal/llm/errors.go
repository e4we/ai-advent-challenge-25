package llm

import "fmt"

type OllamaError struct {
	Code    int
	Message string
}

func (e *OllamaError) Error() string {
	if e.Code > 0 {
		return fmt.Sprintf("ollama error (HTTP %d): %s", e.Code, e.Message)
	}
	return e.Message
}
