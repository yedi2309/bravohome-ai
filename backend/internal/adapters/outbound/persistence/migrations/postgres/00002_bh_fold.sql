-- 00002_bh_fold: función de plegado de acentos y mayúsculas para búsquedas.
-- En SQLite la registra el driver (internal/infrastructure/sqlite) con NFD +
-- eliminación de marcas; aquí se implementa con translate() sobre los
-- caracteres latinos con diacríticos habituales, sin depender de la
-- extensión unaccent (que requiere privilegios de superusuario).
-- Equivalente funcional de sqlite3/00002_bh_fold.sql.

-- +goose Up
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION bh_fold(t text) RETURNS text
LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE AS $$
  SELECT lower(translate(
    t,
    'ÁÀÂÄÃÅĀĂĄáàâäãåāăąÉÈÊËĒĖĘĚéèêëēėęěÍÌÎÏĪĮíìîïīįÓÒÔÖÕŌŐóòôöõōőÚÙÛÜŪŮŰŲúùûüūůűųÑŃŇñńňÇĆČçćčÝŸýÿŚŠśšŹŻŽźżžĎďŤťŘřĽĺľ',
    'AAAAAAAAAaaaaaaaaaEEEEEEEEeeeeeeeeIIIIIIiiiiiiOOOOOOOoooooooUUUUUUUUuuuuuuuuNNNnnnCCCcccYYyySSssZZZzzzDdTtRrLll'
  ));
$$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION IF EXISTS bh_fold(text);
