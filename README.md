HiveMind
========

_Distributed File Storage Using JavaScript Botnets_

A Go port of [Sean T. Malone's original Ruby on Rails project](https://github.com/seantmalone/HiveMind).
The original author's presentation and demo are at [seantmalone.com/projects](http://www.seantmalone.com/projects).

Abstract
--------
Some data is too sensitive or volatile to store on systems you own. What if we could
store it somewhere else without compromising security or availability, while leveraging
intended functionality to do so? This software creates a distributed file store built
on top of a JavaScript botnet. Files are AES-encrypted, split into blocks, and
replicated across browsers of website visitors. They can seize your server — but the
data's not there.

What changed in the Go port
---------------------------
- **Single static binary** — no Ruby, no Rails, no Redis, no MySQL, no Capistrano
- **SQLite** replaces both MySQL and Redis (block data, node tracking, command queues)
- **No framework** — plain `net/http` with Go 1.22+ pattern routing
- **One port** — WebSocket upgrades happen on the same HTTP server (`coder/websocket`)
- **Embedded assets** — templates and static JS compiled into the binary
- **`crypto/aes` + `crypto/sha256`** — stdlib AES-256-CBC, no external crypto deps
- **Replication loop** runs as a background goroutine

Dependencies: `coder/websocket`, `google/uuid`, `modernc.org/sqlite` (pure Go).

Setup & Operation
-----------------
This is research software. Use at your own risk.

```
cd hivemind-go
go run .
```

The server starts on `:8080` by default. Environment variables:

| Variable | Default | Description |
|---|---|---|
| `PORT` | `8080` | Listen port |
| `DATABASE_PATH` | `hivemind.db` | SQLite database path |
| `NODE_HTTP_BASE` | `http://localhost:8080` | HTTP base URL reported to bot clients |
| `NODE_WS_BASE` | `ws://localhost:8080` | WebSocket base URL reported to bot clients |

To build the botnet, direct browser traffic to `http://[server]/node.html`. This
loads the bot JavaScript, which connects back via WebSocket (or AJAX fallback) and
begins storing/serving file blocks from `localStorage`.

Management endpoints (`/file`, `/node/index`) are protected with HTTP Basic Auth
(default: `username` / `letmeinthehive`).

Origin
------
The original Rails project grew out of musings about HTML5 `localStorage` and its
potential as a distributed storage substrate. This Go port preserves the same
architecture — AES encryption, block splitting, dual WS/AJAX node protocol, and
continuous replication — while collapsing the entire stack into a single binary.

Disclaimer
----------
This is a research project, not production software. Nothing in this software
constitutes legal advice. Do not use for illegal purposes.
