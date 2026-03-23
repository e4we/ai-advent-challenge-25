package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"ragchat/internal/domain"
	"ragchat/internal/llm"
	"ragchat/internal/rag"
	"ragchat/internal/storage"

	"github.com/google/uuid"
)

type ChatConfig struct {
	MaxMessagesInPrompt int
	RAGTopK             int
	RAGMinScore         float64
	TaskUpdateInterval  int
}

type ChatRequest struct {
	UserMessage string
	UseRAG      bool
}

type ChatEvent struct {
	Type    string // "source", "token", "done", "error", "warning", "task_update"
	Token   string
	Sources []domain.RetrievedChunk
	Err     error
}

type ChatService struct {
	llmClient      llm.LLMClient
	retriever      rag.Retriever
	historyRepo    *storage.HistoryRepo
	taskStateRepo  *storage.TaskStateRepo
	promptBuilder  *PromptBuilder
	config         ChatConfig

	mu                   sync.Mutex
	currentConversationID string
	messageCount         int
}

func (s *ChatService) GetConversationID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.currentConversationID
}

func (s *ChatService) setConversationID(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.currentConversationID = id
}

func (s *ChatService) incrementAndGetMessageCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.messageCount++
	return s.messageCount
}

func (s *ChatService) resetMessageCount() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.messageCount = 0
}

func NewChatService(
	llmClient llm.LLMClient,
	retriever rag.Retriever,
	historyRepo *storage.HistoryRepo,
	taskStateRepo *storage.TaskStateRepo,
	promptBuilder *PromptBuilder,
	cfg ChatConfig,
) *ChatService {
	return &ChatService{
		llmClient:     llmClient,
		retriever:     retriever,
		historyRepo:   historyRepo,
		taskStateRepo: taskStateRepo,
		promptBuilder: promptBuilder,
		config:        cfg,
	}
}

func (s *ChatService) NewConversation(ctx context.Context, title string) (domain.Conversation, error) {
	now := time.Now().UTC()
	conv := domain.Conversation{
		ID:        uuid.New().String(),
		Title:     title,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := s.historyRepo.CreateConversation(ctx, conv); err != nil {
		return domain.Conversation{}, err
	}
	s.setConversationID(conv.ID)
	s.resetMessageCount()
	return conv, nil
}

func (s *ChatService) ContinueConversation(ctx context.Context, id string) error {
	_, err := s.historyRepo.GetConversation(ctx, id)
	if err != nil {
		return err
	}
	s.setConversationID(id)
	s.resetMessageCount()
	return nil
}

func (s *ChatService) Chat(ctx context.Context, req ChatRequest) (<-chan ChatEvent, error) {
	convID := s.GetConversationID()
	if convID == "" {
		conv, err := s.NewConversation(ctx, "Новый диалог")
		if err != nil {
			return nil, err
		}
		convID = conv.ID
	}

	ch := make(chan ChatEvent, 32)
	go func() {
		defer close(ch)

		// Get history
		history, err := s.historyRepo.GetMessages(ctx, convID, s.config.MaxMessagesInPrompt)
		if err != nil {
			ch <- ChatEvent{Type: "error", Err: err}
			return
		}

		// RAG
		var chunks []domain.RetrievedChunk
		if req.UseRAG {
			chunks, err = s.retriever.Retrieve(ctx, req.UserMessage, rag.RetrieveOptions{
				TopK:     s.config.RAGTopK,
				MinScore: s.config.RAGMinScore,
			})
			if err != nil {
				ch <- ChatEvent{Type: "error", Err: err}
				return
			}
			if len(chunks) > 0 {
				ch <- ChatEvent{Type: "source", Sources: chunks}
			}
		}

		// Task state
		var taskState *domain.TaskState
		if s.taskStateRepo != nil {
			ts, tsErr := s.taskStateRepo.Get(ctx, convID)
			if tsErr == nil {
				taskState = &ts
			}
		}

		// Build prompt
		msgs := s.promptBuilder.Build(PromptParams{
			TaskState:       taskState,
			RetrievedChunks: chunks,
			History:         history,
			UserMessage:     req.UserMessage,
		})

		// Stream
		stream, err := s.llmClient.GenerateStream(ctx, llm.GenerateRequest{Messages: msgs})
		if err != nil {
			ch <- ChatEvent{Type: "error", Err: err}
			return
		}

		var response strings.Builder
		for chunk := range stream {
			if chunk.Err != nil {
				ch <- ChatEvent{Type: "error", Err: chunk.Err}
				return
			}
			response.WriteString(chunk.Content)
			ch <- ChatEvent{Type: "token", Token: chunk.Content}
		}

		// Save messages
		now := time.Now().UTC()
		userMsg := domain.Message{
			ID:             uuid.New().String(),
			ConversationID: convID,
			Role:           "user",
			Content:        req.UserMessage,
			CreatedAt:      now,
		}
		if err := s.historyRepo.AddMessage(ctx, userMsg); err != nil {
			ch <- ChatEvent{Type: "warning", Err: fmt.Errorf("saving user message: %w", err)}
		}

		fullResponse := response.String()
		assistantMsg := domain.Message{
			ID:             uuid.New().String(),
			ConversationID: convID,
			Role:           "assistant",
			Content:        fullResponse,
			Sources:        extractSources(chunks),
			CreatedAt:      now,
		}
		if err := s.historyRepo.AddMessage(ctx, assistantMsg); err != nil {
			ch <- ChatEvent{Type: "warning", Err: fmt.Errorf("saving assistant message: %w", err)}
		}

		msgCount := s.incrementAndGetMessageCount()

		// Task state extraction
		if s.taskStateRepo != nil && s.config.TaskUpdateInterval > 0 &&
			msgCount%s.config.TaskUpdateInterval == 0 {
			s.extractAndUpdateTaskState(ctx, convID, ch)
		}

		ch <- ChatEvent{Type: "done"}
	}()

	return ch, nil
}

func (s *ChatService) extractAndUpdateTaskState(ctx context.Context, convID string, ch chan<- ChatEvent) {
	n := s.config.TaskUpdateInterval * 2
	recentMsgs, err := s.historyRepo.GetMessages(ctx, convID, n)
	if err != nil {
		return
	}

	currentTS, _ := s.taskStateRepo.Get(ctx, convID)

	var currentJSON string
	if currentTS.Goal != "" {
		data, _ := json.Marshal(currentTS)
		currentJSON = string(data)
	} else {
		currentJSON = "Пусто — это начало диалога"
	}

	var msgText strings.Builder
	for _, m := range recentMsgs {
		fmt.Fprintf(&msgText, "[%s]: %s\n", m.Role, m.Content)
	}

	systemPrompt := `Ты — экстрактор структурированных данных из диалога.
Проанализируй последние сообщения в контексте текущего состояния задачи.

Текущее состояние задачи:
` + currentJSON + `

Последние сообщения:
` + msgText.String() + `

Верни JSON (и только JSON, без markdown):
{
  "goal": "обновлённая цель или null если не изменилась",
  "new_constraints": [{"text": "...", "source": "user|inferred"}],
  "new_facts": [{"text": "...", "category": "requirement|decision|clarification"}],
  "new_terms": {"термин": "определение"},
  "summary": "обновлённое резюме или null"
}`

	resp, err := s.llmClient.Generate(ctx, llm.GenerateRequest{
		System:   systemPrompt,
		Messages: []llm.ChatMessage{{Role: "user", Content: "Извлеки данные из диалога."}},
	})
	if err != nil {
		return
	}

	var extracted struct {
		Goal           *string           `json:"goal"`
		NewConstraints []domain.Constraint `json:"new_constraints"`
		NewFacts       []domain.Fact       `json:"new_facts"`
		NewTerms       map[string]string  `json:"new_terms"`
		Summary        *string           `json:"summary"`
	}

	content := strings.TrimSpace(resp.Content)
	// Try to extract JSON from response
	if idx := strings.Index(content, "{"); idx >= 0 {
		if end := strings.LastIndex(content, "}"); end >= idx {
			content = content[idx : end+1]
		}
	}

	if err := json.Unmarshal([]byte(content), &extracted); err != nil {
		return
	}

	// Merge
	if extracted.Goal != nil && *extracted.Goal != "" {
		currentTS.Goal = *extracted.Goal
	}
	currentTS.ConversationID = convID

	for _, c := range extracted.NewConstraints {
		if !containsConstraint(currentTS.Constraints, c.Text) {
			currentTS.Constraints = append(currentTS.Constraints, c)
		}
	}

	for _, f := range extracted.NewFacts {
		if !containsFact(currentTS.Facts, f.Text) {
			currentTS.Facts = append(currentTS.Facts, f)
		}
	}

	if currentTS.Terms == nil {
		currentTS.Terms = make(map[string]string)
	}
	for k, v := range extracted.NewTerms {
		currentTS.Terms[k] = v
	}

	if extracted.Summary != nil && *extracted.Summary != "" {
		currentTS.Summary = *extracted.Summary
	}

	if err := s.taskStateRepo.Save(ctx, currentTS); err != nil {
		ch <- ChatEvent{Type: "warning", Err: fmt.Errorf("saving task state: %w", err)}
		return
	}
	ch <- ChatEvent{Type: "task_update"}
}

func containsConstraint(constraints []domain.Constraint, text string) bool {
	norm := strings.ToLower(strings.TrimSpace(text))
	for _, c := range constraints {
		if strings.ToLower(strings.TrimSpace(c.Text)) == norm {
			return true
		}
	}
	return false
}

func containsFact(facts []domain.Fact, text string) bool {
	norm := strings.ToLower(strings.TrimSpace(text))
	for _, f := range facts {
		if strings.ToLower(strings.TrimSpace(f.Text)) == norm {
			return true
		}
	}
	return false
}

func extractSources(chunks []domain.RetrievedChunk) []domain.Source {
	sources := make([]domain.Source, len(chunks))
	for i, c := range chunks {
		sources[i] = c.Source
	}
	return sources
}
