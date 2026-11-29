# Jeeves

A minimal self-hosted AI chat app with a Jeeves persona, streaming OpenRouter
responses, persistent conversations, optional server-side web/datetime tools,
and image, PDF, and text attachments.

## Run

```sh
cp .env.example .env
# Set OPENROUTER_API_KEY and JEEVES_PASSWORD in .env
go run .
```

Jeeves listens on `127.0.0.1:3000` by default. Conversations and attachments
are stored in `jeeves.sqlite`.

## Configuration

| Variable | Description | Default |
|---|---|---|
| `OPENROUTER_API_KEY` | OpenRouter API key; required to send messages | none |
| `JEEVES_MODELS` | Comma-separated model slugs available in the chat dropdown | `openai/gpt-5.2` |
| `JEEVES_MODEL` | Default model; falls back to the first available model | first `JEEVES_MODELS` entry |
| `JEEVES_TOOLS` | Comma-separated OpenRouter server tools, such as `web_search,datetime` | none |
| `JEEVES_SYSTEM_PROMPT` | Inline system prompt override | embedded Jeeves prompt |
| `JEEVES_SYSTEM_PROMPT_FILE` | Markdown file used when the inline override is empty | embedded Jeeves prompt |
| `JEEVES_PASSWORD` | Web login password | `changeme` |
| `JEEVES_DB_PATH` | SQLite database path | `jeeves.sqlite` |
| `HOST` | Listen address | `127.0.0.1` |
| `PORT` | Listen port | `3000` |
| `COOKIE_SECURE` | Only send the session cookie over HTTPS | `false` |

The model selected in the composer is saved per conversation. OpenRouter server
tools run remotely; no tool credentials are sent to the browser.

## Attachments

PNG, JPEG, WebP, and GIF images are sent as vision inputs. PDFs use OpenRouter's
file content parts. UTF-8 text and code files are inlined as fenced code blocks
and included in later turns. Images and PDFs are also replayed in later turns.
Attachments are limited to 10 MB each; text files are limited to 200 KB, and the
entire multipart request is limited to 32 MB.

## Docker

From the repository root:

```sh
docker build -t jeeves -f apps/jeeves/Dockerfile .
```

Or use the app-local Compose file:

```sh
docker compose up --build
```

Mount `/data` to persist the database. To customize the persona without a
rebuild, mount a markdown file and set `JEEVES_SYSTEM_PROMPT_FILE` to its path.
