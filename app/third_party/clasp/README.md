# CLASP translator (copy)

The Anthropic Messages ⇄ OpenAI Chat Completions translator of [CLASP](https://github.com/jedarden/CLASP)
by jedarden, MIT licence (LICENSE, beside this file).

Copied from commit `770bef9ff5b339cd29e8485c88d865aae69f8ed0` (2026-12-06):

- `internal/translator/*.go` → `translator/`, tests included
- `pkg/models/*.go` → `models/`
- `internal/logging` → `logging/`: replaced by two silent functions (the only ones the translator calls)

Changes: the import paths (`github.com/jedarden/clasp/...` → `athanor/third_party/clasp/...`), and a stream's real
input tokens (and those read from the service's cache) sent in its `message_delta`, where Claude Code counts them:
`message_start` only had a placeholder of 100 (`models/types.go` Usage and MessageDeltaUsage, `translator/stream.go`
emitMessageDelta, marked "Athanor"); and `message_start` now announces the request's input as Athanor estimates it
(`translator/stream.go` SetInputEstimate, marked "Athanor"), so a session's context is seen while the answer comes;
and a stream's blocks are opened one at a time, each with its own index and closed once (`translator/stream.go` openBlock,
closeBlocks, emitWholeTool, marked "Athanor"): OpenRouter gives its finish reason twice, and Claude Code refused the answer as malformed.
To update: copy the same files from a newer commit, redo the import paths, run `go test ./third_party/clasp/...`.
Athanor's own code that uses it: `app/ia_traducteur.go`.
