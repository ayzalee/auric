# Auric frontend — Phase 2

There is no frontend in Phase 1. **Do not scaffold a React app here
yet.**

Phase 1 ships only the server and its tiny status page, served by Go
at `GET /` — a page that reports whether the server is up and what
the WhatsApp session is doing. It is explicitly not a chat UI.

## What Phase 2 will build here

A React + TypeScript + Vite + Tailwind app that talks to the Phase 1
server:

- Chat list and chat view (messages from the app DB, via the API).
- Message sending (via the HTTP send endpoint Phase 2 adds).
- Pairing page: render the QR code streamed over `/ws`.
- Connection state, contacts, groups — all against the server's
  HTTP/WebSocket API, not against WhatsApp directly.

Until Phase 2 starts, this directory intentionally contains only this
README.
