# Jeeves

A minimal self-hosted AI chat app with a Jeeves persona, streaming OpenRouter
responses, persistent conversations, optional server-side web/datetime tools,
and image, PDF, and text attachments. Ships with a web UI and a terminal UI.

## Run

Web server:

```sh
cp .env.example .env
# Set OPENROUTER_API_KEY and JEEVES_PASSWORD in .env
go run . server
```

Jeeves listens on `127.0.0.1:3000` by default. Conversations and attachments
are stored in `jeeves.sqlite`.

Terminal UI (local mode — reads the same SQLite database and `.env`):

```sh
go run .            # or: go run . tui [--db PATH]
```

Terminal UI (remote mode — talks to a running server's API):

```sh
go run . auth       # save remote URL + API key to ~/.config/jeeves/config.toml
go run . tui
# or ad hoc:
go run . tui -r https://chat.example.com -k $JEEVES_API_KEY
```

TUI keys: `enter` open, `c` new conversation, `d` delete (with confirm),
`R` rename, `p` share (toggle public/private; copies the share link when
making a conversation public in remote mode), `i`/`enter` write, `ctrl+s` send,
`esc` back / abort a streaming reply, `m` cycle model, `r` toggle reasoning,
`y` copy last reply, `o` open in browser (remote), `Y` copy link (remote;
copies the public `/j/` link when the conversation is shared), `?` help,
`q` quit. Attachments are web-only for now; the TUI sends text messages.

## HTTP API

When `JEEVES_API_KEY` is set, the server exposes JSON/SSE endpoints for the
remote TUI (all require the `x-api-key` header; `/api` returns 403 while no
key is configured):

```
GET    /api/models
GET    /api/conversations
POST   /api/conversations                    {"model": "..."} (optional)
GET    /api/conversations/{short_id}/messages
PATCH  /api/conversations/{short_id}          {"title": "...", "public": true|false}
DELETE /api/conversations/{short_id}
POST   /api/conversations/{short_id}/messages {"content": "...", "model": "..."}
```

The send endpoint streams the same SSE events as the web UI (`content`,
`reasoning`, `error`, `done`). Conversation lists only include conversations
that already have messages; a freshly created one stays reachable by its
short ID until then.

## Sharing

Any conversation can be toggled between private (the default) and public.
Public conversations get a short, session-free link at `/j/{short_id}` that
renders the conversation read-only — no composer, no controls. Use the
Share button in the web chat header (Copy link grabs the `/j/` URL) or the
`p` key in the TUI; `Y` copies the share link for public conversations. The
public link keeps working until the conversation is made private again.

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
| `JEEVES_API_KEY` | API key for `/api` endpoints and remote TUI requests | none (`/api` disabled) |
| `JEEVES_REMOTE_URL` | Default remote URL for the TUI | none (local mode) |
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
