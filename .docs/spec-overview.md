# RAG CLI Chat — Общее описание и архитектура

## Назначение
CLI мини-чат, который:
- Хранит историю диалога (SQLite)
- При каждом вопросе ищет контекст в базе документов через RAG (Qdrant)
- Отвечает с учётом найденной информации (Ollama)
- Всегда выводит источники
- Ведёт "память задачи" (task state): цель, ограничения, термины, факты

## Стек
- **Язык**: Go
- **LLM**: Ollama (модели настраиваются в конфиге)
- **Vector store**: Qdrant (docker-compose)
- **Персистентность**: SQLite (история, task state, метаданные документов)
- **Форматы документов**: .txt, .md, .pdf, .docx, .html

## Принятые решения
| Решение | Выбор | Обоснование |
|---------|-------|-------------|
| Vector store | Qdrant | Масштабируемость, REST API, docker-friendly |
| Деплой Qdrant | docker-compose | Простота для разработки |
| Загрузка документов | Папка rag-index-src/ + REPL-команда | Гибкость: авто и ручной режим |
| Модели | Конфигурируемые | Разные модели для чата, эмбеддингов, task extraction |
| Персистентность | SQLite | Надёжно, без внешних зависимостей |
| Task state update | Гибридный | Каждые N сообщений, компромисс скорость/точность |

---

## Структура проекта

```
ragchat/
├── cmd/ragchat/main.go           # Точка входа
├── internal/
│   ├── config/config.go          # Загрузка YAML конфига
│   ├── domain/                   # Доменные типы
│   │   ├── message.go            # Message, Conversation
│   │   ├── chunk.go              # Chunk, Source
│   │   ├── document.go           # Document, DocumentMeta
│   │   └── task.go               # TaskState, Constraint, Fact
│   ├── repl/                     # REPL чат-интерфейс
│   │   └── repl.go               # Цикл ввода-вывода (bufio.Scanner)
│   ├── llm/                      # Ollama LLM клиент
│   │   ├── client.go             # Интерфейс
│   │   └── ollama.go             # Реализация
│   ├── embedding/                # Ollama Embedding клиент
│   │   ├── embedder.go           # Интерфейс
│   │   └── ollama.go             # Реализация
│   ├── vectorstore/              # Абстракция vector store
│   │   ├── store.go              # Интерфейс
│   │   └── qdrant.go             # Реализация Qdrant
│   ├── rag/                      # Retrieval
│   │   ├── retriever.go          # Поиск + ранжирование
│   │   └── ranker.go             # Пост-обработка результатов
│   ├── indexer/                  # Индексация документов
│   │   ├── service.go            # Оркестрация
│   │   ├── watcher.go            # fsnotify автоиндексация
│   │   └── chunker/              # Стратегии чанкинга
│   │       ├── chunker.go        # Интерфейс + фабрика
│   │       ├── text.go           # .txt (fixed)
│   │       ├── markdown.go       # .md (structural)
│   │       ├── pdf.go            # .pdf (page_aware)
│   │       ├── docx.go           # .docx (structural)
│   │       └── html.go           # .html (structural)
│   ├── parser/                   # Извлечение текста
│   │   ├── parser.go             # Интерфейс
│   │   ├── registry.go           # Реестр парсеров
│   │   ├── pdf.go
│   │   ├── docx.go
│   │   └── html.go
│   ├── chat/                     # Чат-сервис
│   │   ├── service.go            # Оркестрация запрос → ответ
│   │   └── prompt.go             # Сборка промптов
│   └── storage/                  # SQLite репозитории
│       ├── sqlite.go             # Инициализация, миграции
│       ├── history.go            # HistoryRepository
│       ├── task.go               # TaskStateRepository
│       └── document.go           # DocumentRepository
├── config.yaml                   # Конфиг по умолчанию
├── docker-compose.yml
├── go.mod
└── rag-index-src/                # Документы для RAG-индексации
```

---

## Ключевые интерфейсы

### LLMClient
- `Generate(ctx, GenerateRequest) (GenerateResponse, error)`
- `GenerateStream(ctx, GenerateRequest) (<-chan StreamChunk, error)`

### Embedder
- `Embed(ctx, text string) ([]float32, error)`
- `EmbedBatch(ctx, texts []string) ([][]float32, error)`
- `Dimensions() int`

### VectorStore
- `CreateCollection(ctx, name string, dimensions int) error`
- `Upsert(ctx, collection string, points []VectorPoint) error`
- `Search(ctx, collection string, query SearchQuery) ([]SearchResult, error)`
- `Delete(ctx, collection string, filter PointFilter) error`
- `CollectionExists(ctx, name string) (bool, error)`

### Parser
- `Parse(ctx, filePath string) (ParsedDocument, error)`
- `SupportedExtensions() []string`

### Chunker
- `Chunk(doc ParsedDocument, opts ChunkOptions) ([]Chunk, error)`

### Retriever
- `Retrieve(ctx, query string, opts RetrieveOptions) ([]RetrievedChunk, error)`

### ChatService
- `Chat(ctx, ChatRequest) (<-chan ChatEvent, error)`
- `NewConversation(ctx, title string) (Conversation, error)`
- `ContinueConversation(ctx, conversationID string) error`

### HistoryRepository
- `CreateConversation(ctx, conv) error`
- `GetConversation(ctx, id) (Conversation, error)`
- `ListConversations(ctx, limit, offset) ([]Conversation, error)`
- `AddMessage(ctx, conversationID, msg) error`
- `GetMessages(ctx, conversationID, limit) ([]Message, error)`
- `DeleteConversation(ctx, id) error`

### TaskStateRepository
- `Get(ctx, conversationID) (TaskState, error)`
- `Save(ctx, state) error`
- `Delete(ctx, conversationID) error`

### DocumentRepository
- `Upsert(ctx, doc DocumentMeta) error`
- `Get(ctx, filePath) (DocumentMeta, error)`
- `List(ctx) ([]DocumentMeta, error)`
- `Delete(ctx, filePath) error`
- `NeedsReindex(ctx, filePath, modTime, hash) (bool, error)`

---

## Flow запроса (пользователь → ответ)

```
1. Пользователь вводит вопрос в CLI
2. REPL → ChatService.Chat(request)
3. ChatService:
   a. HistoryRepository.GetMessages() — последние N сообщений
   b. TaskStateRepository.Get() — текущий task state
   c. Retriever.Retrieve(query) — поиск контекста в Qdrant
      - Embedder.Embed(query) → вектор
      - VectorStore.Search(vector) → чанки
      - Ranker.Rerank() → отфильтрованные чанки
   d. PromptBuilder.Build() — собирает промпт:
      - системный промпт (роль, инструкции)
      - task state (цель, ограничения, факты)
      - RAG-контекст (чанки с источниками)
      - история диалога
   e. LLMClient.GenerateStream() — стриминг ответа
   f. Вывод ответа + источников в REPL
   g. HistoryRepository.AddMessage() — сохранение
   h. Проверка: пора ли обновить task state (каждые N сообщений)
      - Если да: LLMClient.Generate() → извлечение JSON → TaskStateRepository.Save()
```

---

## Схемы данных

### SQLite

**conversations**: id (TEXT PK), title (TEXT), created_at, updated_at

**messages**: id (TEXT PK), conversation_id (TEXT FK), role (TEXT), content (TEXT), sources_json (TEXT), token_count (INT), created_at

**task_states**: conversation_id (TEXT PK FK), goal (TEXT), constraints_json (TEXT), facts_json (TEXT), terms_json (TEXT), summary (TEXT), updated_at

**documents**: file_path (TEXT PK), file_name (TEXT), file_hash (TEXT), file_size (INT), chunk_count (INT), format (TEXT), indexed_at, modified_at

### Qdrant (коллекция `documents`)

Payload каждого point:
- chunk_id, file_path, file_name, format, content, section, page, chunk_index, total_chunks, indexed_at

ID point = UUID v5 от (file_path + chunk_index) — детерминированный, перезаписывается при переиндексации.

---

## Конфигурация (config.yaml)

```yaml
ollama:
  base_url: "http://localhost:11434"
  timeout: 120s

models:
  chat:
    name: "llama3.1:8b"
    temperature: 0.7
    max_tokens: 2048
  embedding:
    name: "nomic-embed-text"
  task_extractor:
    name: "llama3.1:8b"
    temperature: 0.1

rag:
  collection_name: "documents"
  top_k: 5
  min_score: 0.3

chunking:
  default_chunk_size: 1000
  default_overlap: 200
  strategies:
    md: "structural"
    txt: "fixed"
    pdf: "page_aware"
    docx: "structural"
    html: "structural"

indexer:
  watch_dir: "rag-index-src"
  auto_watch: true
  batch_size: 50

storage:
  sqlite_path: "ragchat.db"

history:
  max_messages_in_prompt: 10

task_state:
  update_interval: 3        # каждые N сообщений

logging:
  level: "info"
  format: "text"
```

---

## Запуск и REPL-команды

Запуск: `ragchat` (без аргументов, сразу входит в REPL).
Единственный флаг при запуске: `ragchat --config path/to/config.yaml`

При старте:
1. Загрузить конфиг
2. Инициализировать все компоненты
3. Проиндексировать `rag-index-src/` (если auto_watch: true)
4. Войти в REPL

```
REPL-команды (вводятся в чате через /):

/help                         Список команд
/quit, /exit                  Выход

/new                          Новый диалог
/switch <id>                  Переключиться на диалог
/history                      Список диалогов
/history show <id>            Показать диалог
/history delete <id>          Удалить диалог
/history clear                Очистить всю историю

/index                        Статус индекса
/index add <path...>          Добавить файлы/папку
/index remove <path...>       Удалить из индекса
/index rebuild                Полная переиндексация

/task                         Показать task state
/task goal <text>             Установить цель
/task constraint <text>       Добавить ограничение
/task reset                   Сбросить task state

/sources                      Повторить источники последнего ответа
/norag                        Следующий вопрос без RAG

Обычный текст → отправляется как вопрос в чат с RAG.
```

---

## Поэтапный план реализации

| Этап | Название | Зависимости | Описание |
|------|----------|-------------|----------|
| 1 | Фундамент | — | domain, config, SQLite, docker-compose, go.mod |
| 2 | Ollama-клиенты | Этап 1 | LLM client, Embedding client |
| 3 | Индексация | Этап 1, 2 | Парсеры, чанкинг, Qdrant клиент, IndexerService |
| 4 | RAG | Этап 2, 3 | Retriever, PromptBuilder, форматирование источников |
| 5 | Чат-сервис | Этап 1, 2, 4 | ChatService, HistoryRepo, REPL |
| 6 | Task State + тесты | Этап 1, 2, 5 | TaskState, Watcher, сценарии тестирования |

Подробное описание каждого этапа — в отдельных файлах `spec-stage-N.md`.
