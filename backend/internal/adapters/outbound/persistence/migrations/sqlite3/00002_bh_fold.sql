-- 00002_bh_fold: en SQLite la función bh_fold(text) la registra el driver
-- (internal/infrastructure/sqlite) en cada conexión, así que esta versión no
-- cambia el esquema. Existe para mantener la numeración idéntica a
-- postgres/00002_bh_fold.sql.

-- +goose Up
SELECT 1;

-- +goose Down
SELECT 1;
