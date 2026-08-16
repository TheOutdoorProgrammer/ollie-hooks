# 6. Adapt host protocols at the rule-engine boundary

## Status

Accepted.

## Context and problem statement

ollie-hooks began as a Claude Code hook runner, but Codex now exposes a command-hook protocol with overlapping lifecycle events.
Most policies are host-independent: a credential in a prompt is still a credential, and a hard-wrapped Markdown sentence is still hard-wrapped.
The payloads and response envelopes are not identical.
Codex names file edits `apply_patch`, requires an explicit allow decision with an input rewrite, reports failed commands through `PostToolUse`, cannot replace completed tool output, and has no equivalent to Claude's `MessageDisplay` stream.

The design needs to reuse one policy implementation without claiming equivalence where a host cannot provide it.

## Considered options

1. **Maintain a separate Codex runner and Codex-specific rules.** This isolates protocols cleanly, but duplicates every policy and guarantees behavioral drift.
2. **Limit both hosts to their common denominator.** This gives one simple contract, but throws away Claude's safe output rewriting and streamed display support.
3. **Normalize host differences at the shared engine boundary.** Rules keep using one event and result API, while decoding, tool aliases, response envelopes, wiring, and unsupported capabilities remain host adapters.

## Decision outcome

Option 3.

The incoming event identifies its host from host-specific fields.
Codex `apply_patch` is normalized as an edit alias and parsed into every touched file, so edit rules retain their existing `Write`, `Edit`, and `MultiEdit` declarations.
Response construction emits the envelope required by that host.
Wiring and diagnostics accept an explicit host and omit events the host cannot deliver.

Capabilities are preserved according to their security property, not forced into superficially similar JSON.
When Codex cannot replace an unsafe post-tool result, ollie-hooks withholds the entire result and supplies a reason.
When Codex cannot stream display rewrites, `mermaid-stream` is reported as unsupported and its session guidance is omitted.
User notes that Claude would paint on the next streamed message are pinned to the current Codex event instead.

### Consequences

Good:

- One rule implementation and one configuration apply to both hosts.
- Existing third-party rules keep their public API and gain Codex support when their declared events exist there.
- Multi-file Codex patches are checked file by file rather than only inspecting the first path.
- Diagnostics state unsupported behavior explicitly.
- Secret output never reaches the model merely because Codex lacks an output-rewrite field.

Bad:

- Host detection and response construction now carry protocol-specific branches that must track both platforms.
- `secret-redact` stops the Codex turn instead of letting it continue with a sanitized result.
- `mermaid-stream` cannot operate on Codex unless Codex adds a streamed-display hook.
- Generated wiring is host-specific, so users running both hosts maintain two hook configurations.
