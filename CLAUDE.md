# ragchat

CLI-чат с RAG-поиском по документам. Go, Ollama, Qdrant, SQLite.

## Stack

- **Go 1.25** — основной язык
- **Ollama** — LLM (llama3.1:8b) и эмбеддинги (nomic-embed-text)
- **Qdrant** — векторное хранилище
- **SQLite (modernc)** — история, task state, метаданные документов
- **Docker Compose** — только Qdrant

## Project structure

```
cmd/ragchat/main.go       — точка входа
internal/
  config/                 — загрузка config.yaml
  domain/                 — доменные модели (Message, Chunk, Document, TaskState)
  chat/                   — ChatService, PromptBuilder, стриминг ответов
  repl/                   — интерактивный REPL с командами (/help, /index, /task, ...)
  llm/                    — клиент Ollama (Generate, GenerateStream)
  embedding/              — эмбеддинги через Ollama
  vectorstore/            — Qdrant клиент
  rag/                    — Retriever, Ranker
  indexer/                — IndexerService, Watcher (fsnotify), чанкеры
  parser/                 — парсеры документов (md, txt, pdf, docx, html)
  storage/                — SQLite репозитории (history, document, task)
config.yaml               — конфигурация
docker-compose.yml        — Qdrant
rag-index-src/            — папка для документов (auto-watch)
```

## Build & Run

```bash
go build -o ragchat ./cmd/ragchat
docker compose up -d    # Qdrant
./ragchat               # или: ./ragchat -config path/to/config.yaml
```

## Key conventions

- Язык интерфейса и комментариев: русский
- Конфигурация через `config.yaml`, переопределение через `config.local.yaml`
- Файлы для индексации кладутся в `rag-index-src/` (auto-watch)
- Поддерживаемые форматы: `.md`, `.txt`, `.pdf`, `.docx`, `.html`
- Стратегии чанкинга: `structural` (md, docx, html), `fixed` (txt), `page_aware` (pdf)

## Testing

```bash
go test ./...
```
