# Этап 5: Чат-сервис + REPL

## Общее описание
Оркестрация полного цикла: пользователь вводит вопрос → RAG → LLM → стриминг ответа → сохранение истории → вывод источников. Чистый REPL на `bufio.Scanner`, без внешних библиотек для CLI.

Зависимости: Этап 1 (domain, config, storage), Этап 2 (LLM client), Этап 4 (RAG, PromptBuilder).

---

## Задачи

### 5.1. HistoryRepository (`internal/storage/history.go`)

- `SQLiteHistoryRepo` структура: db (*sql.DB)
- Методы:
  - `CreateConversation(ctx, conv domain.Conversation) error` — INSERT
  - `GetConversation(ctx, id string) (domain.Conversation, error)` — SELECT
  - `ListConversations(ctx, limit, offset int) ([]domain.Conversation, error)` — SELECT с пагинацией, ORDER BY updated_at DESC
  - `AddMessage(ctx, conversationID string, msg domain.Message) error` — INSERT + UPDATE conversations.updated_at
  - `GetMessages(ctx, conversationID string, limit int) ([]domain.Message, error)` — SELECT ORDER BY created_at ASC, LIMIT
  - `DeleteConversation(ctx, id string) error` — DELETE CASCADE (messages тоже)

### 5.2. ChatService (`internal/chat/service.go`)

- `ChatService` структура:
  - llm (LLMClient)
  - retriever (Retriever)
  - historyRepo (HistoryRepository)
  - taskStateRepo (TaskStateRepository) — может быть nil на этом этапе
  - promptBuilder (*PromptBuilder)
  - config (ChatConfig)
  - currentConversationID (string)

- `NewChatService(deps...) *ChatService`

- `NewConversation(ctx, title string) (domain.Conversation, error)`:
  1. Создать UUID
  2. historyRepo.CreateConversation(conv)
  3. Установить currentConversationID

- `ContinueConversation(ctx, id string) error`:
  1. historyRepo.GetConversation(id) — проверить существование
  2. Установить currentConversationID

- `Chat(ctx, req ChatRequest) (<-chan ChatEvent, error)`:
  1. Запустить горутину, вернуть канал ChatEvent
  2. В горутине:
     a. historyRepo.GetMessages(conversationID, config.maxMessagesInPrompt) → history
     b. Если req.UseRAG:
        - retriever.Retrieve(req.UserMessage, opts) → chunks
        - Отправить ChatEvent{Type: "source", Sources: chunks}
     c. taskStateRepo.Get(conversationID) → taskState (если repo != nil)
     d. promptBuilder.Build(PromptParams{taskState, chunks, history, userMessage}) → messages
     e. llm.GenerateStream(GenerateRequest{messages}) → stream
     f. Читать stream, отправлять ChatEvent{Type: "token", Token: ...}
     g. При done:
        - historyRepo.AddMessage(userMessage)
        - historyRepo.AddMessage(fullAssistantResponse + sources)
        - Отправить ChatEvent{Type: "done"}
        - Закрыть канал

- `ChatRequest` — conversationID (string), userMessage (string), useRAG (bool)
- `ChatEvent` — type (string: "source"/"token"/"done"/"error"/"task_update"), token (string), sources ([]RetrievedChunk), err (error)

### 5.3. REPL (`internal/repl/repl.go`)

**Ввод**: `bufio.NewScanner(os.Stdin)` — стандартная библиотека Go, без внешних зависимостей.

- `REPL` структура:
  - chatService (*ChatService)
  - indexerService (*IndexerService)
  - historyRepo (HistoryRepository)
  - taskStateRepo (TaskStateRepository)
  - scanner (*bufio.Scanner)
  - lastSources ([]RetrievedChunk) — для /sources
  - skipRAGOnce (bool) — для /norag

- `NewREPL(deps...) *REPL`
- `Run(ctx context.Context) error` — основной цикл

**Цикл REPL**:
1. При старте — создать новый диалог (ChatService.NewConversation)
2. Вывести приветствие и подсказку `/help`
3. Цикл:
   a. Вывести промпт `> `
   b. `scanner.Scan()` → прочитать строку
   c. Если строка начинается с `/` → обработать как команду
   d. Иначе → отправить как вопрос в ChatService.Chat()
   e. Читать ChatEvent из канала:
      - "source" → сохранить в lastSources
      - "token" → `fmt.Print(token)` — стриминг в терминал
      - "done" → `fmt.Println()` + вывести источники (FormatSources)
      - "error" → вывести ошибку
      - "task_update" → тихо (логирование)

**Обработка /-команд** (switch по первому слову):
- `/help` → вывести список команд
- `/quit`, `/exit` → return nil (выход из REPL)
- `/new` → ChatService.NewConversation(), вывести "Новый диалог создан"
- `/switch <id>` → ChatService.ContinueConversation(id)
- `/history` → historyRepo.ListConversations(), вывести таблицу
- `/history show <id>` → historyRepo.GetMessages(), вывести форматированно
- `/history delete <id>` → подтверждение ("y/n"), historyRepo.DeleteConversation()
- `/history clear` → подтверждение, удалить все
- `/index` → indexerService.Status(), вывести
- `/index add <path>` → indexerService.IndexFile/IndexDir(path)
- `/index remove <path>` → indexerService.RemoveFile(path)
- `/index rebuild` → подтверждение, indexerService.Rebuild()
- `/task` → taskStateRepo.Get(), вывести форматированно
- `/task goal <text>` → установить цель вручную
- `/task constraint <text>` → добавить ограничение
- `/task reset` → подтверждение, taskStateRepo.Delete()
- `/sources` → повторно вывести lastSources
- `/norag` → skipRAGOnce = true, вывести "Следующий вопрос без RAG"
- Неизвестная команда → "Неизвестная команда. /help для списка."

### 5.4. Точка входа (`cmd/ragchat/main.go`)

**main.go**:
1. Разобрать единственный флаг `--config` из `os.Args`
2. Загрузить config
3. Инициализировать SQLite (NewDB + Migrate)
4. Создать Ollama LLM client
5. Создать Ollama Embedder
6. Создать Qdrant VectorStore
7. Проверить/создать коллекцию в Qdrant
8. Создать Retriever
9. Создать IndexerService
10. Если auto_watch: true → проиндексировать rag-index-src/, запустить Watcher в горутине
11. Создать ChatService
12. Создать REPL, запустить REPL.Run()
13. При выходе — graceful shutdown (остановить watcher, закрыть БД)

Парсинг `--config` — через `flag` из стандартной библиотеки (без Cobra).

---

## Критерии успеха
- `ragchat` запускает REPL
- Ввод вопроса → стриминг ответа в терминал → вывод источников
- `/new` создаёт новый диалог, `/switch` переключает
- `/history` показывает все диалоги
- При перезапуске предыдущие диалоги доступны из SQLite
- `/norag` → следующий вопрос без поиска
- `/quit` корректно завершает программу

## Резюме
После этого этапа: полностью рабочий REPL-чат с RAG, историей и выводом источников. Остаётся добавить task state и тестовые сценарии (Этап 6).
