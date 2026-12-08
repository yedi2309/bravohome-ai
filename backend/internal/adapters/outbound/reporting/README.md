# reporting

- `CSVCodec` (`out.InventoryCSV`): CSV `BH.*` con BOM UTF-8, rutas jerárquicas escapadas (`/`, `;`, `\`), neutralización de fórmulas al exportar y lista de materiales valorada.
- `ZipArchive` (`out.BackupArchive`): backup ZIP con `manifest.json`, una tabla JSON por cada una de las 10 tablas y los blobs. Al leer aplica una lista blanca de nombres (anti Zip Slip), límites de tamaño, de entradas y de proporción de compresión (anti Zip Bomb) y JSON estricto.
- `wire.go` es el formato de cable (`schemaVersion` 1). Cambiarlo exige subir `transfer.SchemaVersion`.

Fuzzing: `FuzzCSVRead` y `FuzzBackupOpen`.
