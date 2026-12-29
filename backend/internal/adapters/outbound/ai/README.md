# ai

`GeminiAdapter` (Search Grounding) y `CloudVisionAdapter` (WEB_DETECTION). Fase 6.

- `OllamaEnricher` (`ollama.go`): modelo de visión local servido por Ollama (`gemma4:e2b`). Sin Internet: descarta precio, URLs y fuentes.
- `ChainEnricher` (`chain.go`): prueba los proveedores en orden. Con `BRAVOHOME_AI_OLLAMA_URL` el orden es Ollama → Gemini + Vision (ADR-020).
