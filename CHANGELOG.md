# Changelog

## [1.4.1] - 2027-01-01

### Fixes
- Messages are read with their line breaks (#51): lines, quotes, lists and lines of code were glued together. Code and `[fixed]` blocks keep their indentation; runs of empty lines are reduced to one.
- Edit notices ("Message édité par …") are left out of messages, as intended; signatures of several lines are left out entirely.

## [1.4.0] - 2027-01-01

### Features
- Private conversations (#15): `hfr_mp_list` / `hfr mp-list` lists them with their unread state, `hfr_mp_read` / `hfr mp-read` reads one (last page by default), `hfr_mp_reply` / `hfr mp-reply` replies in one. Replies go through the account guard. Reading marks the conversation as read; listing and replying do not.

### Fixes
- The outcome of every write is read from HFR's notice only, not from the whole page.
- A write whose answer is lost or carries no notice says that the result is unknown and has to be checked on HFR, instead of a plain failure that invites sending it twice.
- The notice of a closed topic is recognized, and any other notice from HFR is quoted in the error.

## [1.3.1] - 2026-12-31

### Features
- The MCP server starts without credentials: reads are anonymous, the other tools return an error (#42).

### Fixes
- Page counts now come from the pagination row only (#34). When logged in, `hfr_read` with `page=0` returned page 2 instead of the last page on topics short enough to list every page; links to other topics could also inflate the total.
- Print mode sees every print page, and `last=N` returns the newest N posts of the topic instead of the end of its first 1000.
- A session HFR no longer accepts is renewed once, then the request is sent again; writes go through the account guard again first (#44). A first login that failed on the network is retried on the next call; one that HFR refused is not.
- A topic page without any message is an error, not an empty topic (#44).
- `hfr_whoami` asks HFR whether the session is still valid (#44) and shows the userId again; `id:` constraints work (#47).

### Infrastructure
- CI runs the tests.

## [1.3.0] - 2026-12-31

### Features
- Optional browser profile (`HFR_BROWSER_PROFILE=chrome` / `browser_profile=chrome`): Chrome TLS/HTTP2 fingerprint and headers, to get past HFR's Cloudflare challenge. The User-Agent keeps a trailing `hfr-mcp/<version>` token. Off by default.

### Fixes
- HTTP status is now checked: a Cloudflare challenge or a 4xx/5xx answer is an explicit error instead of an empty result or a misleading login failure.

### Infrastructure
- Dependency: `bogdanfinn/tls-client` 1.16.0 (release binaries roughly double in size).

## [1.2.0] - 2026-06-14

### Features
- Identity guard (#32): writes (`hfr_reply`, `hfr_edit`, `hfr_create_topic`, `hfr_mp` / `reply`, `edit`, `new`, `mp`) are refused when the logged-in account doesn't match the expected one. Fail-closed by default.
- Expected account declared via `HFR_EXPECT_LOGIN` (env) / `expect_login=` (config) server-side, and per-call via the `expect` MCP parameter or the `--pseudo` CLI flag. Typed syntax: `pseudo:<name>`, `id:<n>`, bare numeric → userId.
- `HFR_ALLOW_UNGUARDED_WRITES=1` opt-out for the historical (unguarded) behaviour.
- New `hfr_whoami` MCP tool / `hfr whoami` CLI command: report the active account (pseudo + userId) and the expected account.
- Write results now report the account effectively used.
- Email-notify subscription control on reply (#31): `hfr_reply` preserves the topic's email-notification state instead of silently unsubscribing, and can change it — `notify` MCP parameter / `--notify on|off` CLI flag (empty = keep). Invalid values are rejected before posting. The reply result reports the effective subscription state.

### Fixes
- Login hardening: client state is mutated only on full success — a failed `hash_check`/profile fetch no longer leaves a half-authenticated client.
- `hfr_reply` no longer disables the topic's email notification when posting (#31).

### Infrastructure
- Dependency: `modelcontextprotocol/go-sdk` 1.4.1 → 1.6.1.
- CI/Release workflows opt JS actions into Node 24 (Node 20 deprecated on GitHub runners from 2026-06-16).

## [1.1.0] - 2026-04-11

### Features
- `hfr_topics` / `hfr topics`: list topics in a category (#13)
- `hfr_cats` / `hfr cats`: list all categories and subcategories (#23)
- `hfr_create_topic` / `hfr new`: create a new topic in any category
- `--file` flag: read content from a file or stdin for new/reply/edit commands
- `-o` flag: write read/print output to a file instead of stdout/context (#22)
- Output file mode in MCP: `output` parameter on `hfr_read` writes to file and returns summary

### Infrastructure
- Release workflow: cross-compiled binaries for linux/amd64, linux/arm64, darwin/amd64, darwin/arm64, windows/amd64

### Docs
- README rewritten in French with Mermaid roadmap chart

## [1.0.0] - 2025-04-06

First stable release. Full MCP server + CLI for forum.hardware.fr.

### Features
- MCP server with 5 tools: `hfr_read`, `hfr_reply`, `hfr_edit`, `hfr_quote`, `hfr_mp`
- CLI binary with matching commands: read, print, reply, edit, quote, mp, version
- Print mode: ~1000 posts/page, no signatures (~4x lighter per post)
- Batch concurrent read: page ranges with goroutines (`from:to`, `last-N:last`)
- Last page resolution: `page=0` or `last` fetches the last page automatically
- Multiquote: cite multiple messages in one request via HFR cookie mechanism
- Content cleaning: strip signatures, edit notices, cite counters
- Config file support: `./hfr.conf` or `~/.config/hfr/config`, env vars override
- File permissions check: warns if config readable by others
- `--auth` flag for explicit login on read-only commands
- Lazy login on MCP: connection to HFR only on first tool call
- Custom User-Agent (`hfr-mcp/1.0.0`)
- `hfr version` / `hfr-mcp --version`

### Infrastructure
- CI: golangci-lint v2 + build both binaries (GitHub Actions)
- Dependabot: weekly Go module updates

### Bug fixes
- Success detection: handle feminine "postee" alongside "poste"
- Quote fetching: use `message.php` with `numrep` (not `forum2.php`)
- Pagination parsing: filter on `sujet_` prefix to avoid false positives
- Lazy login: don't block MCP handshake with login attempt

## [0.1.0] - 2025-04-05

Initial prototype. MCP server only, basic reply/edit/mp.
