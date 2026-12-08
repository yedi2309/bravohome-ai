# worker

- `Consumers`: consumidores de las colas `thumbnails` (2 goroutines), `collection_export` y `collection_import` (1 cada una). Decodifican el mensaje en JSON estricto, llaman a `in.JobRunner` con timeout y recuperación de pánicos, y siempre confirman el mensaje.
- `Scheduler` y `DefaultTasks`: purgas de sesiones, tokens de restablecimiento, invitaciones y backups de más de 7 días (al arrancar y cada 24 h), y notificaciones de mantenimiento evaluadas cada hora en punto (se envían a las 08:00, hora local).
