package hook

import (
	"context"
	"strings"
	"testing"
)

func blockingRule(id string, findings ...Finding) Rule {
	return Rule{
		ID: id, Events: []EventName{PreToolUse}, EnabledByDefault: true,
		Check: func(context.Context, *Event) []Finding { return findings },
	}
}

func noteEvent() *Event {
	return &Event{HookEventName: PreToolUse, ToolName: "Edit", SessionID: "s1",
		ToolInput: []byte(`{"file_path":"/repo/cmd/main.go"}`)}
}

// flush streams one delta through Decide and returns the envelope, which is
// where queued notes are due to appear.
func flush(t *testing.T, session, delta string) string {
	t.Helper()
	out, err := Decide(&Event{HookEventName: MessageDisplay, SessionID: session,
		MessageID: "m1", Delta: delta, Final: true})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// The author decides what shows: a finding with a UserNote queues a line that
// paints atop the session's next streamed message.
func TestUserNoteQueuesForTheNextMessage(t *testing.T) {
	writeUserConfig(t, "")
	withOnlyRule(t, blockingRule("lint",
		Finding{Message: "a", UserNotes: []UserNote{{Note: "told the agent to fix 2 lint issues"}}}))
	out, err := Decide(noteEvent())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "systemMessage") {
		t.Errorf("notes must not ride systemMessage and its says: framing: %s", out)
	}
	// The envelope is JSON, so the blank line separating notes from the delta
	// arrives as the escaped \n\n sequence.
	shown := flush(t, "s1", "next message text")
	for _, want := range []string{`"displayContent"`, `[ollie-hooks] lint: told the agent to fix 2 lint issues\n\nnext message text`} {
		if !strings.Contains(shown, want) {
			t.Errorf("flushed delta missing %q: %s", want, shown)
		}
	}
	if again := flush(t, "s1", "later delta"); again != "" {
		t.Errorf("notes must flush once, got %s", again)
	}
}

func TestCodexPinsQueuedNotesToTheCurrentEvent(t *testing.T) {
	writeUserConfig(t, "")
	withOnlyRule(t, blockingRule("lint",
		Finding{Message: "a", UserNotes: []UserNote{{Note: "told the agent to fix one issue"}}}))
	ev := noteEvent()
	ev.Model = "gpt-5"
	out, err := Decide(ev)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"systemMessage":"↓\n[ollie-hooks] lint: told the agent to fix one issue"`) {
		t.Errorf("Codex must pin a note it cannot stream later: %s", out)
	}
	if shown := flush(t, "s1", "next message text"); shown != "" {
		t.Errorf("a pinned Codex note must not remain queued: %s", shown)
	}
}

func TestNoUserNoteMeansNoScreenLine(t *testing.T) {
	writeUserConfig(t, "")
	withOnlyRule(t, blockingRule("lint", Finding{Message: "a"}, Finding{Message: "b"}))
	out, err := Decide(noteEvent())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"permissionDecision":"deny"`) {
		t.Errorf("the deny itself must survive: %s", out)
	}
	if shown := flush(t, "s1", "next message text"); shown != "" {
		t.Errorf("the framework must not synthesize a note the author never wrote: %s", shown)
	}
}

// lint advises rather than checks, and it is the poster child for notes: how
// the model hears a rule must not decide whether the user sees it fire.
func TestAdviceUserNoteQueues(t *testing.T) {
	writeUserConfig(t, "")
	withOnlyRule(t, Rule{
		ID: "lint", Events: []EventName{PostToolUse}, EnabledByDefault: true,
		Advise: func(context.Context, *Event) *Advice {
			return &Advice{Text: "golangci-lint reported 3 issues", UserNotes: []UserNote{{Note: "told the agent to fix 3 issues"}}}
		},
	})
	out, err := Decide(&Event{HookEventName: PostToolUse, ToolName: "Edit", SessionID: "s1"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"additionalContext"`) {
		t.Errorf("the model's advice channel must survive: %s", out)
	}
	if !strings.Contains(flush(t, "s1", "text"), "[ollie-hooks] lint: told the agent to fix 3 issues") {
		t.Error("advice UserNote never flushed")
	}
}

// A severity downgrade to advisory reroutes the model channel, not the user's.
func TestAdvisoryFindingsKeepTheirNote(t *testing.T) {
	writeUserConfig(t, "[rules.lint]\nenabled = true\nseverity = \"advisory\"\n")
	withOnlyRule(t, blockingRule("lint",
		Finding{Message: "unquoted variable", UserNotes: []UserNote{{Note: "told the agent to fix 1 issue"}}}))
	out, err := Decide(noteEvent())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, `"permissionDecision"`) {
		t.Errorf("an advisory must not block: %s", out)
	}
	if !strings.Contains(flush(t, "s1", "text"), "[ollie-hooks] lint: told the agent to fix 1 issue") {
		t.Error("advisory note lost")
	}
}

func TestAnnounceOffSilencesARule(t *testing.T) {
	writeUserConfig(t, "[rules.lint]\nenabled = true\nannounce = false\n")
	withOnlyRule(t, blockingRule("lint", Finding{Message: "a", UserNotes: []UserNote{{Note: "noisy"}}}))
	if _, err := Decide(noteEvent()); err != nil {
		t.Fatal(err)
	}
	if shown := flush(t, "s1", "text"); shown != "" {
		t.Errorf("announce = false must leave the screen alone, got %s", shown)
	}
}

// Sessions must not read each other's queue: the state is scoped by session.
func TestNotesStayInTheirSession(t *testing.T) {
	writeUserConfig(t, "")
	withOnlyRule(t, blockingRule("lint", Finding{Message: "a", UserNotes: []UserNote{{Note: "session one only"}}}))
	if _, err := Decide(noteEvent()); err != nil {
		t.Fatal(err)
	}
	if shown := flush(t, "other-session", "text"); shown != "" {
		t.Errorf("another session flushed s1's notes: %s", shown)
	}
	if !strings.Contains(flush(t, "s1", "text"), "session one only") {
		t.Error("s1's notes lost")
	}
}

// Queued notes compose with a Display rewrite of the same delta instead of
// fighting it: the rewrite happens, the notes go on top.
func TestNotesComposeWithADisplayRewrite(t *testing.T) {
	writeUserConfig(t, "")
	withOnlyRule(t, blockingRule("lint", Finding{Message: "a", UserNotes: []UserNote{{Note: "one note"}}}))
	if _, err := Decide(noteEvent()); err != nil {
		t.Fatal(err)
	}
	restore := SwapRegistry([]Rule{{
		ID: "shout", Events: []EventName{MessageDisplay}, EnabledByDefault: true,
		Display: func(_ context.Context, ev *Event) *DisplayContent {
			return &DisplayContent{Text: strings.ToUpper(ev.Delta)}
		},
	}})
	defer restore()
	shown := flush(t, "s1", "quiet text")
	if !strings.Contains(shown, `[ollie-hooks] lint: one note\n\nQUIET TEXT`) {
		t.Errorf("notes must lead the rewritten delta, got %s", shown)
	}
}

func TestGateNoteIsAuthorControlled(t *testing.T) {
	writeUserConfig(t, "")
	withOnlyRule(t, Rule{
		ID: "gate", Events: []EventName{PreToolUse}, EnabledByDefault: true,
		Gate: func(context.Context, *Event) *Decision {
			return &Decision{Permission: PermissionDeny, Reason: "no",
				UserNotes: []UserNote{{Note: "denied the deploy"}}}
		},
	})
	if _, err := Decide(noteEvent()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(flush(t, "s1", "text"), "[ollie-hooks] gate: denied the deploy") {
		t.Error("gate UserNote never flushed")
	}
}

func TestMutationNoteIsAuthorControlled(t *testing.T) {
	writeUserConfig(t, "")
	withOnlyRule(t, Rule{
		ID: "env", Events: []EventName{PreToolUse}, EnabledByDefault: true,
		Rewrite: func(context.Context, *Event) *Mutation {
			return &Mutation{UpdatedInput: map[string]any{"command": "x"},
				UserNotes: []UserNote{{Note: "rewrote the command"}}}
		},
	})
	if _, err := Decide(noteEvent()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(flush(t, "s1", "text"), "[ollie-hooks] env: rewrote the command") {
		t.Error("mutation UserNote never flushed")
	}
}

// The user's config outranks the author: notes = "system" relocates a queued
// note to the envelope, notes = "display" does the reverse.
func TestConfigOverridesNotePlacement(t *testing.T) {
	writeUserConfig(t, "[rules.lint]\nenabled = true\nnotes = \"system\"\n")
	withOnlyRule(t, blockingRule("lint",
		Finding{Message: "a", UserNotes: []UserNote{{Note: "relocated"}}}))
	out, err := Decide(noteEvent())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"systemMessage":"↓\n[ollie-hooks] lint: relocated"`) {
		t.Errorf("notes = \"system\" must pin a queued note to the envelope: %s", out)
	}
	if shown := flush(t, "s1", "text"); shown != "" {
		t.Errorf("a relocated note must not also queue, got %s", shown)
	}

	writeUserConfig(t, "[rules.lint]\nenabled = true\nnotes = \"display\"\n")
	out, err = Decide(noteEvent())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "systemMessage") {
		t.Errorf("notes = \"display\" must keep the envelope clean: %s", out)
	}
	if !strings.Contains(flush(t, "s1", "text"), "[ollie-hooks] lint: relocated") {
		t.Error("displayed note lost")
	}
}

// System notes pin to the event's own envelope instead of queueing: framed by
// the harness's "<Event> says:", led by a newline so the note sits under it.
func TestSystemNotePinsToTheEvent(t *testing.T) {
	writeUserConfig(t, "")
	withOnlyRule(t, blockingRule("lint",
		Finding{Message: "a", UserNotes: []UserNote{{System: true, Note: "fix this now"}}}))
	out, err := Decide(noteEvent())
	if err != nil {
		t.Fatal(err)
	}
	// The leading newline survives via the ↓ whitespace guard, JSON-escaped.
	if !strings.Contains(out, `"systemMessage":"↓\n[ollie-hooks] lint: fix this now"`) {
		t.Errorf("system note must pin to the envelope on its own line: %s", out)
	}
	if shown := flush(t, "s1", "text"); shown != "" {
		t.Errorf("a system note must not also queue, got %s", shown)
	}
}
