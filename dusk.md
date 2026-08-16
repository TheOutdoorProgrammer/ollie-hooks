---
dusk: v1alpha1
namespace: stout
kind: repository
name: ollie-hooks
title: Ollie Hooks
attributes:
  install: brew TheOutdoorProgrammer/tap/ollie-hooks
  language: go
  visibility: public
---

A deterministic rule engine for Claude Code and Codex hooks, and the gate local agent sessions run through.

Both hosts can run several handlers for one lifecycle event without giving those handlers a shared precedence model.
ollie-hooks registers as one handler and composes rules internally, so ordering is deterministic and precedence lives in one place.
Everything ships disabled, and the shared configuration is `~/.config/ollie-hooks/config.toml`.

A rule declares the events it runs on and exactly one verb.
`Check` produces findings, `Advise` is context that can never block, `Gate` is the only verb that can approve, `Rewrite` changes tool input or output, and `Display` changes what appears on screen.
Severity and timeout belong to the operator rather than the rule author.
Out-of-process rules use the same capability-scoped JSON protocol.

Host differences are normalized at the engine boundary (adr/0006).
Codex `apply_patch` maps to the edit tools and every file in a multi-file patch is checked.
Codex shell tools map to the semantic `Bash` alias.
Generated wiring selects the host explicitly with `ollie-hooks hook codex`, and `ollie-hooks wiring <host> --check` plus `ollie-hooks doctor <host>` diagnose each setup.

Codex cannot replace a completed non-MCP tool result, so `secret-redact` preserves its security property there by withholding the unsafe result and stopping the turn.
Codex also has no `MessageDisplay` equivalent, so `mermaid-stream` is Claude-only and is reported as unsupported instead of being wired as a dead rule.
User notes that Claude would paint onto the next streamed message are pinned to the current Codex event.

`hook/` is the public API and the only surface a rule may use, built-ins included (adr/0004).
`rules/<name>/` contains one built-in each, `hook/hooktest/` carries event fixtures, and `cmd/ollie-hooks/` is the CLI.
Run `make docs` after changing rule metadata because `docs/rules.md`, `config.example.toml`, and the README rule table are generated from the registry.

A repository can carry `.ollie-hooks.toml`, but it does nothing until `ollie-hooks trust` is run inside it.
Even then, a project may tune pure configuration but cannot point the tool at a program to run (adr/0005).

## Gotchas

Rules fail open, which also means a broken rule can be silent (adr/0003).
`OLLIE_HOOKS_DEBUG=1` prints why rules ran or skipped, and `ollie-hooks doctor <host>` checks configuration, wiring, binaries, rule state, and project trust.
The deliberate exception is `FailClosedOnTimeout`, which `secret-scan` sets because an unscanned prompt is exactly the failure it prevents.

`mermaid-stream` needs Claude Code's `verbose` setting off.
Verbose shows the original text and silently defeats `MessageDisplay` replacement.

Registration is loud on purpose.
A misspelled event, or a verb the event cannot express, panics at startup rather than registering a rule that never fires.
