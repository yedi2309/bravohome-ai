-- 00003_ai_credentials: claves de IA externas de cada usuario (Gemini,
-- Anthropic, OpenAI y Cloud Vision), cifradas con AES-256-GCM por el
-- servidor antes de guardarlas (ADR-021). Idéntica a
-- sqlite3/00003_ai_credentials.sql.

-- +goose Up
ALTER TABLE "users" ADD COLUMN "ai_credentials" bytea NULL;

-- +goose Down
ALTER TABLE "users" DROP COLUMN "ai_credentials";
