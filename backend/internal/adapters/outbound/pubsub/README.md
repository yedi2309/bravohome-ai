# pubsub

- `EventBus` (`out.EventPublisher`): bus de eventos en proceso con un canal de 100 mensajes (ADR-013).
- `GoCloudQueue` (`out.JobQueue`): colas de trabajos sobre gocloud.dev/pubsub con la plantilla `BRAVOHOME_DATABASE_PUB_SUB_CONN_STRING` (`mem://{{ .Topic }}`). Abre temas y suscripciones al arrancar. SQS, NATS, Kafka y RabbitMQ llegan en la Fase 9 (ADR-014).
