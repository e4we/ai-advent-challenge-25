# Этап 4: RAG (поиск + промпт)

## Общее описание
Retrieval-Augmented Generation: поиск релевантных чанков по запросу, ранжирование, сборка промпта с контекстом и форматирование источников.

Зависимости: Этап 2 (embedding), Этап 3 (vectorstore).

---

## Задачи

### 4.1. Retriever (`internal/rag/retriever.go`)

**Интерфейс**:
- `Retriever` интерфейс:
  - `Retrieve(ctx context.Context, query string, opts RetrieveOptions) ([]RetrievedChunk, error)`
- `RetrieveOptions` — topK (int), minScore (float64), fileFilter ([]string)

**Реализация** — `DefaultRetriever`:
- Структура: embedder (Embedder), store (VectorStore), collectionName (string)
- `NewRetriever(embedder, store, collectionName) *DefaultRetriever`
- Алгоритм:
  1. `embedder.Embed(query)` → вектор запроса
  2. Формирование SearchQuery с filter (если fileFilter задан)
  3. `store.Search(collection, query)` → []SearchResult
  4. Маппинг SearchResult → RetrievedChunk (извлечение content/source из payload)
  5. Передача в Ranker

### 4.2. Ranker (`internal/rag/ranker.go`)

- `Ranker` структура (без интерфейса — внутренний компонент)
- `Rerank(chunks []RetrievedChunk) []RetrievedChunk`
- Логика:
  1. Дедупликация: если два чанка из одного файла с соседними chunkIndex — оставить один с более высоким score, но расширить content (объединить)
  2. Фильтрация по minScore
  3. Сортировка: сначала по score (desc), при равных — по chunkIndex (asc) для сохранения порядка в документе
  4. Ограничение по topK

### 4.3. PromptBuilder (`internal/chat/prompt.go`)

- `PromptBuilder` структура: systemPromptTemplate (string)
- `NewPromptBuilder(systemPrompt string) *PromptBuilder`
- `Build(params PromptParams) []domain.ChatMessage`
- `PromptParams`:
  - taskState (*domain.TaskState, nullable)
  - retrievedChunks ([]domain.RetrievedChunk)
  - history ([]domain.Message)
  - userMessage (string)

**Структура собранного промпта** (system message):

```
{system_prompt из конфига}

## Контекст текущей задачи
Цель: {goal}
Ограничения:
- {constraint_1}
- {constraint_2}
Факты:
- {fact_1}
Термины:
- {term}: {definition}
Резюме: {summary}

## Релевантные фрагменты документации
### Источник 1: {fileName} (секция: {section}, стр. {page})
{content}

### Источник 2: {fileName} (секция: {section})
{content}

...

## Инструкции
- Отвечай на основе предоставленных фрагментов документации.
- Если информации недостаточно — скажи об этом.
- В конце ответа укажи использованные источники в формате:
  [1] файл: секция (стр. N)
```

Затем добавляются сообщения из истории (user/assistant) и последнее сообщение пользователя.

### 4.4. Форматирование источников для CLI

- `FormatSources(chunks []RetrievedChunk) string`
- Вывод в терминале после ответа:

```
━━━ Источники ━━━
[1] document.md — ## Архитектура > ### Компоненты (score: 0.87)
[2] api-spec.pdf — стр. 12 (score: 0.74)
[3] notes.txt — чанк 3 (score: 0.65)
```

- Score отображается с 2 знаками после запятой
- Для markdown: показывается иерархия заголовков
- Для PDF: номер страницы
- Для остальных: номер чанка

---

## Критерии успеха
- Retriever возвращает релевантные чанки по текстовому запросу
- Ranker корректно дедуплицирует соседние чанки
- PromptBuilder формирует валидный массив ChatMessage с system, history, user
- Task state корректно включается в промпт (когда есть) и не ломает промпт (когда нет)
- FormatSources выводит читаемый список источников
- Интеграционный тест: индексация документа → запрос → получение релевантных чанков

## Резюме
После этого этапа: работает полный RAG-пайплайн (запрос → embedding → поиск → ранжирование → промпт). Можно собирать чат-сервис (Этап 5).
