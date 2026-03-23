# Этап 2: Ollama-клиенты (LLM + Embedding)

## Общее описание
Реализация клиентов для взаимодействия с Ollama API: генерация текста (чат) и получение эмбеддингов. Оба клиента — через интерфейсы для тестируемости.

Зависимости: Этап 1 (domain, config).

---

## Задачи

### 2.1. LLM клиент (`internal/llm/`)

**client.go** — интерфейс:
- `LLMClient` интерфейс:
  - `Generate(ctx context.Context, req GenerateRequest) (GenerateResponse, error)`
  - `GenerateStream(ctx context.Context, req GenerateRequest) (<-chan StreamChunk, error)`

- `GenerateRequest` — model (string), system (string), messages ([]ChatMessage), temperature (float64), maxTokens (int)
- `ChatMessage` — role (string), content (string)
- `StreamChunk` — content (string), done (bool), err (error)
- `GenerateResponse` — content (string), tokensUsed (int)

**ollama.go** — реализация:
- `OllamaLLM` структура: baseURL (string), httpClient (*http.Client), timeout (time.Duration)
- `NewOllamaLLM(cfg config.OllamaConfig, modelCfg config.ModelConfig) *OllamaLLM`
- Работает через Ollama API endpoint `/api/chat`
- Стриминг: читает NDJSON построчно, отправляет StreamChunk в канал
- Retry: 3 попытки с exponential backoff при сетевых ошибках
- Таймаут из конфига

### 2.2. Embedding клиент (`internal/embedding/`)

**embedder.go** — интерфейс:
- `Embedder` интерфейс:
  - `Embed(ctx context.Context, text string) ([]float32, error)`
  - `EmbedBatch(ctx context.Context, texts []string) ([][]float32, error)`
  - `Dimensions() int`

**ollama.go** — реализация:
- `OllamaEmbedder` структура: baseURL (string), model (string), httpClient (*http.Client), dimensions (int, lazy-init)
- `NewOllamaEmbedder(cfg config.OllamaConfig, modelName string) *OllamaEmbedder`
- Работает через Ollama API endpoint `/api/embed`
- `EmbedBatch` — отправляет массив текстов в одном запросе (Ollama поддерживает)
- `Dimensions()` — при первом вызове делает тестовый embed, запоминает размерность
- Батчинг: при больших объёмах разбивает на группы по `batch_size` из конфига

### 2.3. Обработка ошибок
- Обёртка для HTTP-ошибок Ollama: `OllamaError` с кодом, сообщением, деталями
- При недоступности Ollama — понятная ошибка с рекомендацией проверить, запущен ли сервис
- При несуществующей модели — подсказка `ollama pull <model>`

---

## Схема взаимодействия с Ollama API

### /api/chat (для LLM)
```
POST /api/chat
{
  "model": "llama3.1:8b",
  "messages": [...],
  "stream": true/false,
  "options": { "temperature": 0.7, "num_predict": 2048 }
}
→ NDJSON stream: {"message": {"content": "..."}, "done": false}
```

### /api/embed (для Embedding)
```
POST /api/embed
{
  "model": "nomic-embed-text",
  "input": ["text1", "text2", ...]
}
→ {"embeddings": [[0.1, 0.2, ...], [0.3, 0.4, ...]]}
```

---

## Критерии успеха
- `OllamaLLM.Generate()` возвращает ответ от Ollama
- `OllamaLLM.GenerateStream()` стримит токены через канал
- `OllamaEmbedder.Embed("test")` возвращает вектор корректной размерности
- `OllamaEmbedder.EmbedBatch(["a", "b"])` возвращает два вектора
- `OllamaEmbedder.Dimensions()` возвращает размерность модели
- При недоступном Ollama — понятное сообщение об ошибке
- Unit-тесты с мок HTTP-сервером

## Резюме
После этого этапа есть: работающее взаимодействие с Ollama для генерации текста и эмбеддингов. Можно индексировать документы (Этап 3) и генерировать ответы (Этап 5).
