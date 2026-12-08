# notify

- `ShoutrrrSender` (`out.NotificationSender`): inyecta en cada servicio de Shoutrrr el cliente HTTP con `publicOnlyDialer` y RedirectGuard, y el mismo dialer para SMTP, XMPP y MQTT. Rechaza los servicios que no admiten inyección y nunca devuelve ni registra la URL.
- `SMTPMailer` (`out.Mailer`): `net/smtp` con TLS implícito en el puerto 465 y STARTTLS obligatorio en el resto, salvo contra loopback. Rechaza la inyección de cabeceras.
