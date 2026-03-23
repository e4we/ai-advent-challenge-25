# Этап 1: Фундамент (domain + config + инфраструктура)

## Общее описание
Создание скелета проекта: доменные типы, конфигурация, инициализация SQLite, docker-compose для Qdrant, go.mod.

Этот этап — основа для всех последующих. Ни один другой пакет не может быть написан без доменных типов и конфигурации.

---

## Задачи

### 1.1. Инициализация Go-модуля
- `go mod init ragchat`
- Создать структуру директорий: `cmd/ragchat/`, `internal/` со всеми подпакетами, `rag-index-src/`
- `cmd/ragchat/main.go` — заглушка точки входа

### 1.2. Доменные типы (`internal/domain/`)

**message.go**:
- `Conversation` — id (string), title (string), createdAt (time.Time), updatedAt (time.Time)
- `Message` — id (string), conversationID (string), role (string: "user"/"assistant"/"system"), content (string), sources ([]Source, nullable), tokenCount (int), createdAt (time.Time)

**chunk.go**:
- `Chunk` — id (string), content (string), embedding ([]float32), source (Source), metadata (map[string]string)
- `Source` — filePath (string), fileName (string), section (string), page (int), chunkIndex (int)
- `RetrievedChunk` — content (string), source (Source), score (float64)

**document.go**:
- `DocumentMeta` — filePath (string), fileName (string), fileHash (string), fileSize (int64), chunkCount (int), format (string), indexedAt (time.Time), modifiedAt (time.Time)
- `ParsedDocument` — content (string), sections ([]Section), metadata (map[string]string)
- `Section` — title (string), content (string), level (int), page (int)

**task.go**:
- `TaskState` — conversationID (string), goal (string), constraints ([]Constraint), facts ([]Fact), terms (map[string]string), summary (string), updatedAt (time.Time)
- `Constraint` — text (string), source (string: "user"/"inferred"), messageID (string), createdAt (time.Time)
- `Fact` — text (string), category (string: "requirement"/"decision"/"clarification"), messageID (string), createdAt (time.Time)

### 1.3. Конфигурация (`internal/config/`)

**config.go**:
- Структура `Config` с вложенными структурами: OllamaConfig, ModelsConfig, RAGConfig, ChunkingConfig, IndexerConfig, StorageConfig, HistoryConfig, TaskStateConfig, LoggingConfig
- `Load(path string) (*Config, error)` — загрузка YAML, мерж с дефолтами
- `(*Config) Validate() error` — проверка обязательных полей, валидация значений
- Дефолтные значения заданы тегами или функцией `defaults()`

**Библиотека**: `gopkg.in/yaml.v3`

### 1.4. SQLite инициализация (`internal/storage/`)

**sqlite.go**:
- `NewDB(path string) (*sql.DB, error)` — открытие БД, настройка WAL mode, foreign keys
- `Migrate(db *sql.DB) error` — применение миграций (embedded SQL через `//go:embed`)
- SQL миграции: создание таблиц conversations, messages, task_states, documents с индексами

**Библиотека**: `modernc.org/sqlite` (pure Go, без CGO) или `github.com/mattn/go-sqlite3`

### 1.5. docker-compose.yml
- Сервис `qdrant`: образ qdrant/qdrant:v1.12.0, порты 6333/6334, volume для данных, healthcheck
- Опциональный профиль `full` с Ollama (для тех, кто хочет всё в docker)

### 1.6. Конфиг по умолчанию
- `config.yaml` в корне проекта с дефолтными значениями

---

## Критерии успеха
- `go build ./...` компилируется без ошибок
- Все доменные типы определены и используются из других пакетов (тест компиляции)
- `Config.Load("config.yaml")` загружает конфиг и возвращает валидный объект
- `NewDB("test.db")` + `Migrate()` создаёт все таблицы
- `docker compose up -d` поднимает Qdrant, healthcheck проходит
- Unit-тесты: загрузка конфига, валидация, миграции

## Резюме
После этого этапа есть: скелет проекта, все типы данных, конфигурация, БД, Qdrant в docker. Можно начинать писать бизнес-логику.
