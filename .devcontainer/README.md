# Probar BravoHome en este Codespace

Este Codespace prepara y arranca BravoHome solo. No hay que ejecutar nada.

1. **Espera a que termine la preparación.** La primera vez se compilan las
   imágenes Docker (5-10 minutos). Cuando acaba, se abre una terminal
   llamada `bravohome` con la URL de la aplicación.
2. **Abre la aplicación** con la URL de esa terminal o desde la pestaña
   **Ports**, puerto **7746**, icono del globo.
3. **Inicia sesión** con `demo@example.com` / `demodemo`. La colección de
   ejemplo tiene 6 artículos.

## Inteligencia artificial

En **Perfil → Inteligencia artificial** cada usuario puede introducir su
propia API key de **Google Gemini**, **Anthropic Claude** u **OpenAI**, y
opcionalmente de **Google Cloud Vision**. Después, el botón de IA al crear
un artículo rellena la ficha a partir de una descripción o una foto. Las
claves se guardan cifradas y no se vuelven a mostrar.

## Si algo no funciona

| Qué pasa | Qué hacer |
|---|---|
| La terminal dice que BravoHome no responde | `docker compose ps` y `docker compose logs --tail 50` |
| Hay que volver a levantarlo | `bash .devcontainer/start.sh` |
| Al entrar aparece un aviso de proxy | Recarga la página: el puerto privado de Codespaces vuelve a pedir la sesión de GitHub |
