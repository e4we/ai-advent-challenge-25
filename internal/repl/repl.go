package repl

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"

	"ragchat/internal/chat"
	"ragchat/internal/domain"
	"ragchat/internal/indexer"
	"ragchat/internal/storage"
)

type REPL struct {
	chatService    *chat.ChatService
	indexerService *indexer.IndexerService
	historyRepo    *storage.HistoryRepo
	taskStateRepo  *storage.TaskStateRepo
	scanner        *bufio.Scanner
	lastSources    []domain.RetrievedChunk
	skipRAGOnce    bool
	watchDir       string
}

func NewREPL(
	chatService *chat.ChatService,
	indexerService *indexer.IndexerService,
	historyRepo *storage.HistoryRepo,
	taskStateRepo *storage.TaskStateRepo,
	watchDir string,
) *REPL {
	return &REPL{
		chatService:    chatService,
		indexerService: indexerService,
		historyRepo:    historyRepo,
		taskStateRepo:  taskStateRepo,
		scanner:        bufio.NewScanner(os.Stdin),
		watchDir:       watchDir,
	}
}

func (r *REPL) Run(ctx context.Context) error {
	// Create initial conversation
	_, err := r.chatService.NewConversation(ctx, "Новый диалог")
	if err != nil {
		return fmt.Errorf("creating initial conversation: %w", err)
	}

	fmt.Println("ragchat — CLI чат с RAG-поиском по документам")
	fmt.Println("Введите /help для списка команд")
	fmt.Println()

	for {
		fmt.Print("> ")
		if !r.scanner.Scan() {
			break
		}

		input := strings.TrimSpace(r.scanner.Text())
		if input == "" {
			continue
		}

		if strings.HasPrefix(input, "/") {
			if quit := r.handleCommand(ctx, input); quit {
				return nil
			}
			continue
		}

		r.handleChat(ctx, input)
	}

	return r.scanner.Err()
}

func (r *REPL) handleChat(ctx context.Context, input string) {
	useRAG := !r.skipRAGOnce
	r.skipRAGOnce = false

	ch, err := r.chatService.Chat(ctx, chat.ChatRequest{
		UserMessage: input,
		UseRAG:      useRAG,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Ошибка: %v\n", err)
		return
	}

	for event := range ch {
		switch event.Type {
		case "source":
			r.lastSources = event.Sources
		case "token":
			fmt.Print(event.Token)
		case "done":
			fmt.Println()
			if len(r.lastSources) > 0 {
				fmt.Print(chat.FormatSources(r.lastSources))
			}
		case "warning":
			fmt.Fprintf(os.Stderr, "\nПредупреждение: %v\n", event.Err)
		case "error":
			fmt.Fprintf(os.Stderr, "\nОшибка: %v\n", event.Err)
		}
	}
}

func (r *REPL) handleCommand(ctx context.Context, input string) bool {
	parts := strings.Fields(input)
	cmd := parts[0]
	args := parts[1:]

	switch cmd {
	case "/help":
		r.printHelp()
	case "/quit", "/exit":
		fmt.Println("До свидания!")
		return true
	case "/new":
		conv, err := r.chatService.NewConversation(ctx, "Новый диалог")
		if err != nil {
			fmt.Fprintf(os.Stderr, "Ошибка: %v\n", err)
		} else {
			fmt.Printf("Новый диалог создан: %s\n", conv.ID[:8])
		}
	case "/switch":
		if len(args) == 0 {
			fmt.Println("Использование: /switch <id>")
			return false
		}
		if err := r.chatService.ContinueConversation(ctx, args[0]); err != nil {
			fmt.Fprintf(os.Stderr, "Ошибка: %v\n", err)
		} else {
			fmt.Printf("Переключено на диалог: %s\n", args[0])
		}
	case "/history":
		r.handleHistory(ctx, args)
	case "/index":
		r.handleIndex(ctx, args)
	case "/task":
		r.handleTask(ctx, args)
	case "/sources":
		if len(r.lastSources) == 0 {
			fmt.Println("Нет источников для отображения.")
		} else {
			fmt.Print(chat.FormatSources(r.lastSources))
		}
	case "/norag":
		r.skipRAGOnce = true
		fmt.Println("Следующий вопрос будет без RAG-поиска.")
	default:
		fmt.Println("Неизвестная команда. /help для списка.")
	}
	return false
}

func (r *REPL) handleHistory(ctx context.Context, args []string) {
	if len(args) == 0 {
		convs, err := r.historyRepo.ListConversations(ctx, 20, 0)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Ошибка: %v\n", err)
			return
		}
		if len(convs) == 0 {
			fmt.Println("Нет диалогов.")
			return
		}
		fmt.Printf("%-36s  %-20s  %s\n", "ID", "Название", "Обновлён")
		for _, c := range convs {
			fmt.Printf("%-36s  %-20s  %s\n", c.ID, c.Title, c.UpdatedAt.Format("2006-01-02 15:04"))
		}
		return
	}

	switch args[0] {
	case "show":
		if len(args) < 2 {
			fmt.Println("Использование: /history show <id>")
			return
		}
		msgs, err := r.historyRepo.GetMessages(ctx, args[1], 100)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Ошибка: %v\n", err)
			return
		}
		for _, m := range msgs {
			role := m.Role
			if role == "user" {
				role = "Вы"
			} else if role == "assistant" {
				role = "AI"
			}
			fmt.Printf("[%s] %s\n\n", role, m.Content)
		}
	case "delete":
		if len(args) < 2 {
			fmt.Println("Использование: /history delete <id>")
			return
		}
		fmt.Print("Удалить диалог? (y/n): ")
		if r.scanner.Scan() && strings.ToLower(strings.TrimSpace(r.scanner.Text())) == "y" {
			if err := r.historyRepo.DeleteConversation(ctx, args[1]); err != nil {
				fmt.Fprintf(os.Stderr, "Ошибка: %v\n", err)
			} else {
				fmt.Println("Диалог удалён.")
			}
		}
	case "clear":
		fmt.Print("Удалить ВСЕ диалоги? (y/n): ")
		if r.scanner.Scan() && strings.ToLower(strings.TrimSpace(r.scanner.Text())) == "y" {
			convs, _ := r.historyRepo.ListConversations(ctx, 1000, 0)
			for _, c := range convs {
				r.historyRepo.DeleteConversation(ctx, c.ID)
			}
			fmt.Println("Все диалоги удалены.")
		}
	default:
		fmt.Println("Использование: /history [show|delete|clear] [id]")
	}
}

func (r *REPL) handleIndex(ctx context.Context, args []string) {
	if len(args) == 0 {
		status, err := r.indexerService.Status(ctx)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Ошибка: %v\n", err)
			return
		}
		fmt.Printf("Документов: %d, Чанков: %d\n", status.TotalDocs, status.TotalChunks)
		if !status.LastIndexedAt.IsZero() {
			fmt.Printf("Последняя индексация: %s\n", status.LastIndexedAt.Format("2006-01-02 15:04:05"))
		}
		for fmt_, count := range status.Formats {
			fmt.Printf("  .%s: %d\n", fmt_, count)
		}
		return
	}

	switch args[0] {
	case "add":
		if len(args) < 2 {
			fmt.Println("Использование: /index add <путь>")
			return
		}
		for _, path := range args[1:] {
			info, err := os.Stat(path)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Ошибка: %v\n", err)
				continue
			}
			if info.IsDir() {
				fmt.Printf("Индексация папки %s...\n", path)
				if err := r.indexerService.IndexDir(ctx, path); err != nil {
					fmt.Fprintf(os.Stderr, "Ошибка: %v\n", err)
				} else {
					fmt.Println("Готово.")
				}
			} else {
				fmt.Printf("Индексация %s...\n", path)
				if err := r.indexerService.IndexFile(ctx, path); err != nil {
					fmt.Fprintf(os.Stderr, "Ошибка: %v\n", err)
				} else {
					fmt.Println("Готово.")
				}
			}
		}
	case "remove":
		if len(args) < 2 {
			fmt.Println("Использование: /index remove <путь>")
			return
		}
		for _, path := range args[1:] {
			if err := r.indexerService.RemoveFile(ctx, path); err != nil {
				fmt.Fprintf(os.Stderr, "Ошибка: %v\n", err)
			} else {
				fmt.Printf("Удалено из индекса: %s\n", path)
			}
		}
	case "rebuild":
		fmt.Print("Полная переиндексация? (y/n): ")
		if r.scanner.Scan() && strings.ToLower(strings.TrimSpace(r.scanner.Text())) == "y" {
			fmt.Println("Переиндексация...")
			if err := r.indexerService.Rebuild(ctx, r.watchDir); err != nil {
				fmt.Fprintf(os.Stderr, "Ошибка: %v\n", err)
			} else {
				fmt.Println("Готово.")
			}
		}
	default:
		fmt.Println("Использование: /index [add|remove|rebuild] [путь]")
	}
}

func (r *REPL) handleTask(ctx context.Context, args []string) {
	convID := r.chatService.GetConversationID()
	if convID == "" {
		fmt.Println("Нет активного диалога.")
		return
	}

	if len(args) == 0 {
		ts, err := r.taskStateRepo.Get(ctx, convID)
		if err != nil {
			fmt.Println("Task state не задан.")
			return
		}
		fmt.Printf("Цель: %s\n", ts.Goal)
		if len(ts.Constraints) > 0 {
			fmt.Println("Ограничения:")
			for _, c := range ts.Constraints {
				fmt.Printf("  - %s\n", c.Text)
			}
		}
		if len(ts.Facts) > 0 {
			fmt.Println("Факты:")
			for _, f := range ts.Facts {
				fmt.Printf("  - [%s] %s\n", f.Category, f.Text)
			}
		}
		if len(ts.Terms) > 0 {
			fmt.Println("Термины:")
			for term, def := range ts.Terms {
				fmt.Printf("  - %s: %s\n", term, def)
			}
		}
		if ts.Summary != "" {
			fmt.Printf("Резюме: %s\n", ts.Summary)
		}
		return
	}

	switch args[0] {
	case "goal":
		if len(args) < 2 {
			fmt.Println("Использование: /task goal <текст>")
			return
		}
		goal := strings.Join(args[1:], " ")
		ts, _ := r.taskStateRepo.Get(ctx, convID)
		ts.ConversationID = convID
		ts.Goal = goal
		if err := r.taskStateRepo.Save(ctx, ts); err != nil {
			fmt.Fprintf(os.Stderr, "Ошибка: %v\n", err)
		} else {
			fmt.Printf("Цель установлена: %s\n", goal)
		}
	case "constraint":
		if len(args) < 2 {
			fmt.Println("Использование: /task constraint <текст>")
			return
		}
		text := strings.Join(args[1:], " ")
		ts, _ := r.taskStateRepo.Get(ctx, convID)
		ts.ConversationID = convID
		ts.Constraints = append(ts.Constraints, domain.Constraint{
			Text:   text,
			Source: "user",
		})
		if err := r.taskStateRepo.Save(ctx, ts); err != nil {
			fmt.Fprintf(os.Stderr, "Ошибка: %v\n", err)
		} else {
			fmt.Printf("Ограничение добавлено: %s\n", text)
		}
	case "reset":
		fmt.Print("Сбросить task state? (y/n): ")
		if r.scanner.Scan() && strings.ToLower(strings.TrimSpace(r.scanner.Text())) == "y" {
			if err := r.taskStateRepo.Delete(ctx, convID); err != nil {
				fmt.Fprintf(os.Stderr, "Ошибка: %v\n", err)
			} else {
				fmt.Println("Task state сброшен.")
			}
		}
	default:
		fmt.Println("Использование: /task [goal|constraint|reset] [текст]")
	}
}

func (r *REPL) printHelp() {
	help := `
Команды:
  /help                      Список команд
  /quit, /exit               Выход

  /new                       Новый диалог
  /switch <id>               Переключиться на диалог
  /history                   Список диалогов
  /history show <id>         Показать диалог
  /history delete <id>       Удалить диалог
  /history clear             Очистить всю историю

  /index                     Статус индекса
  /index add <путь>          Добавить файлы/папку
  /index remove <путь>       Удалить из индекса
  /index rebuild             Полная переиндексация

  /task                      Показать task state
  /task goal <текст>         Установить цель
  /task constraint <текст>   Добавить ограничение
  /task reset                Сбросить task state

  /sources                   Показать источники последнего ответа
  /norag                     Следующий вопрос без RAG

Обычный текст — отправляется как вопрос в чат.
`
	fmt.Print(help)
}
