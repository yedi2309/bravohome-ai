# storage

- `GoCloudBlobAdapter` (`out.BlobStore`) sobre gocloud.dev. Admite `file://` (con `BRAVOHOME_STORAGE_PREFIX_PATH` como directorio) y `mem://`. S3, GCS y Azure llegan en la Fase 9 (ADR-014). Rechaza claves absolutas, con `..`, barras invertidas o caracteres de control.
- `Blake3Hasher` (`out.ContentHasher`): hash de contenido de 64 caracteres hexadecimales para `<gid>/documents/<hash>`.
- `TempSpooler` (`out.Spooler`): copia una subida a un fichero temporal con límite de tamaño y detecta su tipo por contenido.
