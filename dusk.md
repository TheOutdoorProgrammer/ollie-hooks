---
dusk: v1alpha1
namespace: stout
kind: repository
name: ollie-hooks
title: Ollie Hooks
attributes:
  language: go
  visibility: public
  install: brew TheOutdoorProgrammer/tap/ollie-hooks
---

A rule engine for Claude Code hooks, and the gate every local Claude Code session runs through.

Claude Code runs each registered hook as an independent handler in parallel, so two handlers that both want to change the same tool call race, and the last one to finish wins.
This registers as one hook and composes rules inside it, so ordering is deterministic and precedence lives in one place.
Everything ships disabled, and the whole configuration is one file at `~/.config/ollie-hooks/config.toml`.

A rule declares the events it runs on and exactly one verb.
`Check` produces findings, `Advise` is context that can never block, `Gate` is the only verb that can approve, `Rewrite` changes a tool's input before it runs or its output before Claude reads it, and `Display` changes what appears on screen while the transcript keeps the original.
Severity and timeout belong to the operator rather than the rule author, so any `Check` can be demoted to `advisory` or `off` without touching its code.
The same holds for an out-of-process rule, which reads a request on stdin and writes a reply on stdout: its `verb` is a capability rather than a label, picking which field of the reply is read, so a plugin enabled to advise cannot start denying tool calls after an update nobody read.

`hook/` is the public API and the only surface a rule may use, built-ins included (adr/0004), so a built-in that needs something unexported is the signal to export it rather than reach around the wall.
`rules/<name>/` is one built-in each, with `register.go` and `config.go` beside the logic, `hook/hooktest/` carries event fixtures so a rule can be tested without a running Claude Code, and `cmd/ollie-hooks/` is the CLI.
Adding a rule is a new package under `rules/`, a `hook.Register` call, and `make docs`, because `docs/rules.md` is generated from the registry and never hand-edited.
A repository can also carry its own `.ollie-hooks.toml`, but it does nothing until `ollie-hooks trust` is run inside it, and even then a project may only turn rules on and tune pure config, never point the tool at a program to run (adr/0005).

## Gotchas

**Rules fail open, which also means a broken rule is completely silent** (adr/0003).
One that errors, times out, or is missing its tool is abandoned rather than allowed to wedge a session.
`OLLIE_HOOKS_DEBUG=1` prints why each rule ran or was skipped and is the only answer to "my rule does nothing", and `ollie-hooks doctor` covers the other half by strict-parsing the config and naming any key nothing reads.
The one deliberate exception is `FailClosedOnTimeout`, which `secret-scan` sets, because a prompt that went unscanned is precisely the outcome that rule exists to prevent.

**`mermaid-stream` needs Claude Code's `verbose` off.**
Verbose mode shows the original text, so turning it on silently disables every render and the rule looks broken rather than bypassed.

**Registration is loud on purpose.**
A misspelled event, or a verb the event cannot express, panics at startup rather than registering happily and firing never, which is the bug report with nothing to point at.
