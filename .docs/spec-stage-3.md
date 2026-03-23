# Этап 3: Индексация документов

## Общее описание
Полный пайплайн индексации: парсинг документов разных форматов → чанкинг → эмбеддинг → запись в Qdrant. Плюс Qdrant-клиент и DocumentRepository в SQLite.

Зависимости: Этап 1 (domain, config, storage), Этап 2 (embedding).

---

## Задачи

### 3.1. Парсеры (`internal/parser/`)

**parser.go** — интерфейс:
- `Parser` интерфейс:
  - `Parse(ctx context.Context, filePath string) (domain.ParsedDocument, error)`
  - `SupportedExtensions() []string`

**registry.go** — реестр:
- `ParserRegistry` структура: parsers (map[string]Parser — расширение → парсер)
- `NewRegistry() *ParserRegistry` — регистрирует все встроенные парсеры
- `Get(ext string) (Parser, error)` — возвращает парсер по расширению файла

**Реализации**:
- `text.go` — TextParser: читает файл как UTF-8, возвращает одну секцию
- `markdown.go` — MarkdownParser: парсит заголовки (#, ##, ###), формирует секции с иерархией. Библиотека: `github.com/yuin/goldmark` для AST
- `pdf.go` — PDFParser: извлекает текст постранично. Каждая страница — секция с page. Библиотека: `github.com/ledongthuc/pdf` или `github.com/gen2brain/go-fitz` (обёртка MuPDF)
- `docx.go` — DOCXParser: извлекает параграфы, определяет заголовки по стилям. Библиотека: `github.com/nguyenthenguyen/docx` или `github.com/fumiama/go-docx`
- `html.go` — HTMLParser: очищает от скриптов/стилей, извлекает текст по секциям. Библиотека: `github.com/PuerkitoBio/goquery`

### 3.2. Чанкинг (`internal/indexer/chunker/`)

**chunker.go** — интерфейс и фабрика:
- `Chunker` интерфейс:
  - `Chunk(doc domain.ParsedDocument, opts ChunkOptions) ([]domain.Chunk, error)`
- `ChunkOptions` — chunkSize (int), overlap (int)
- `NewChunker(strategy string) Chunker` — фабрика по имени стратегии

**Стратегии**:

**text.go — FixedChunker** (стратегия "fixed"):
- Делит текст на фрагменты по chunkSize символов
- Разрез по ближайшей границе: \n\n → \n → ". " → " "
- Overlap: последние N символов предыдущего чанка добавляются в начало следующего

**markdown.go — StructuralChunker** (стратегия "structural"):
- Каждая секция (заголовок + содержимое до след. заголовка >= уровня) — кандидат
- Секция < 30% chunkSize → мерж с соседней
- Секция > chunkSize → делит по параграфам (fallback на FixedChunker)
- Метаданные: иерархия заголовков ("## A > ### B")

**pdf.go — PageAwareChunker** (стратегия "page_aware"):
- Если страница <= chunkSize → один чанк = одна страница
- Если страница > chunkSize → делит по параграфам внутри страницы
- page всегда заполняется в Source

**docx.go / html.go** — используют StructuralChunker с соответствующими секциями из парсера.

### 3.3. Qdrant клиент (`internal/vectorstore/`)

**store.go** — интерфейс:
- `VectorStore` интерфейс:
  - `CreateCollection(ctx, name string, dimensions int) error`
  - `CollectionExists(ctx, name string) (bool, error)`
  - `Upsert(ctx, collection string, points []VectorPoint) error`
  - `Search(ctx, collection string, query SearchQuery) ([]SearchResult, error)`
  - `Delete(ctx, collection string, filter PointFilter) error`
- `VectorPoint` — id (string), vector ([]float32), payload (map[string]any)
- `SearchQuery` — vector ([]float32), limit (int), minScore (float64), filter (map[string]any)
- `SearchResult` — id (string), score (float64), payload (map[string]any)
- `PointFilter` — conditions (map[string]any) — для удаления по file_path

**qdrant.go** — реализация:
- `QdrantStore` структура: baseURL (string), httpClient (*http.Client)
- `NewQdrantStore(baseURL string) *QdrantStore`
- REST API через HTTP: PUT/POST/DELETE на endpoints Qdrant
- CreateCollection: PUT /collections/{name} с cosine distance
- Upsert: PUT /collections/{name}/points с batch
- Search: POST /collections/{name}/points/search
- Delete: POST /collections/{name}/points/delete с filter

### 3.4. DocumentRepository (`internal/storage/document.go`)
- `SQLiteDocumentRepo` структура: db (*sql.DB)
- `Upsert(ctx, doc DocumentMeta) error` — INSERT OR REPLACE
- `Get(ctx, filePath string) (DocumentMeta, error)`
- `List(ctx) ([]DocumentMeta, error)`
- `Delete(ctx, filePath string) error`
- `NeedsReindex(ctx, filePath string, modTime time.Time, hash string) (bool, error)` — сравнивает file_hash

### 3.5. IndexerService (`internal/indexer/service.go`)
- `IndexerService` структура: парсер registry, chunker factory, embedder, vectorStore, documentRepo, config
- `NewIndexerService(deps...) *IndexerService`
- `IndexFile(ctx, filePath string) error` — полный цикл для одного файла:
  1. Вычислить hash файла (SHA-256)
  2. Проверить NeedsReindex → если нет, skip
  3. parser.Parse(filePath) → ParsedDocument
  4. chunker.Chunk(doc, opts) → []Chunk
  5. embedder.EmbedBatch(chunk texts) → vectors
  6. vectorStore.Delete(filter: file_path=filePath) — удалить старые чанки
  7. vectorStore.Upsert(points with vectors + payload)
  8. documentRepo.Upsert(meta)
- `IndexDir(ctx, dirPath string) error` — рекурсивный обход, IndexFile для каждого
- `RemoveFile(ctx, filePath string) error` — удалить из Qdrant + SQLite
- `Rebuild(ctx) error` — очистить коллекцию, переиндексировать всё
- `Status(ctx) (IndexStatus, error)` — статистика

**IndexStatus**: totalDocs (int), totalChunks (int), lastIndexedAt (time.Time), formats (map[string]int)

### 3.6. REPL-команды индексации (обрабатываются в `internal/repl/repl.go`)
- `/index` — выводит Status
- `/index add <path...>` — вызывает IndexFile/IndexDir
- `/index remove <path...>` — вызывает RemoveFile
- `/index rebuild` — вызывает Rebuild (с подтверждением "y/n")

---

## Генерация ID для Qdrant points

ID = UUID v5 (namespace: фиксированный UUID проекта, name: `filePath + ":" + chunkIndex`)
Это обеспечивает:
- Детерминированность: одинаковый файл+чанк = одинаковый ID
- Перезапись при переиндексации вместо дублирования
- Уникальность между разными файлами

---

## Критерии успеха
- TextParser парсит .txt файл, возвращает ParsedDocument
- MarkdownParser корректно выделяет секции по заголовкам
- PDFParser извлекает текст с номерами страниц
- FixedChunker создаёт чанки заданного размера с overlap
- StructuralChunker не разрезает секции без необходимости
- QdrantStore.CreateCollection/Upsert/Search работают с реальным Qdrant
- IndexerService.IndexFile полностью индексирует файл (parse → chunk → embed → store)
- IndexerService.IndexDir индексирует папку рекурсивно, пропуская неизменённые файлы
- `/index add rag-index-src/` индексирует все файлы из папки
- `/index` показывает корректную статистику

## Резюме
После этого этапа: документы можно загружать, парсить, разбивать на чанки и индексировать в Qdrant. Готова основа для RAG-поиска (Этап 4).
