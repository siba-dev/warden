# 0001: Go and Bubble Tea

Status: accepted

## Decision

Warden is written in **Go, with [Bubble Tea](https://github.com/charmbracelet/bubbletea)** (plus Bubbles and Lip Gloss).

## Context and reasons

- Single static binary (about 10 MB) with no runtime to install.
- Trivial cross-compilation; releases are easy with GoReleaser and GitHub Actions.
- Mature, well-documented TUI ecosystem.
- Warden mostly shells out to `sbx` and parses the output. Goroutines suit polling and log streaming.
- Fast to develop in; the performance of Rust isn't needed for an orchestration UI.

## Alternatives considered

| Option | Verdict |
|---|---|
| Rust + Ratatui | Great binary and performance, but slower to develop and harder to cross-compile. |
| TypeScript (Ink) via Bun/Node SEA | Bundled runtime makes binaries 50-100 MB; more Windows terminal quirks. |
| Python + Textual | Poor single-binary story; breaks the "no installs" goal. |
| .NET + Terminal.Gui | Works with AOT, but larger binaries and a smaller TUI community. |

## Consequences

- One static binary per OS, cross-compiled in CI (see [CI and releases](../contribute/ci-and-releases.md)).
- UI code uses the Bubble Tea, Bubbles and Lip Gloss v2 APIs.
