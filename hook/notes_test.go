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
	return &Event{HookEventName: PreToolUse, ToolName: "Edit",
		ToolInput: []byte(`{"file_path":"/repo/cmd/main.go"}`)}
}

// The user's whole reason for notes: a block that was invisible now says who
// fired, how much, and at what.
func TestBlockingFindingsAnnounceOnScreen(t *testing.T) {
	writeUserConfig(t, "")
	withOnlyRule(t, blockingRule("lint", Finding{Message: "a"}, Finding{Message: "b"}))
	out, err := Decide(noteEvent())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"systemMessage"`, "[ollie-hooks] lint:", "2 findings", "(Edit main.go)"} {
		if !strings.Contains(out, want) {
			t.Errorf("envelope missing %q: %s", want, out)
		}
	}
}

func TestUserNoteReplacesTheDefaultLine(t *testing.T) {
	writeUserConfig(t, "")
	withOnlyRule(t, blockingRule("lint",
		Finding{Message: "a", UserNote: "told the agent to fix 2 lint issues"}))
	out, err := Decide(noteEvent())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "[ollie-hooks] lint: told the agent to fix 2 lint issues") {
		t.Errorf("UserNote should replace the default, got %s", out)
	}
	if strings.Contains(out, "finding") && strings.Contains(out, "sent the agent") {
		t.Errorf("default line should not survive a UserNote: %s", out)
	}
}

// lint runs at advisory severity, and it is the whole poster child for notes:
// downgrading how the model hears a rule must not hide it from the user.
func TestAdvisoryFindingsStillAnnounce(t *testing.T) {
	writeUserConfig(t, "[rules.lint]\nenabled = true\nseverity = \"advisory\"\n")
	withOnlyRule(t, blockingRule("lint", Finding{Message: "unquoted variable"}))
	out, err := Decide(noteEvent())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"[ollie-hooks] lint: sent the agent 1 finding (Edit main.go)", `"additionalContext"`} {
		if !strings.Contains(out, want) {
			t.Errorf("advisory envelope missing %q: %s", want, out)
		}
	}
	if strings.Contains(out, `"permissionDecision"`) {
		t.Errorf("an advisory must not block: %s", out)
	}
}

func TestAnnounceOffSilencesARule(t *testing.T) {
	writeUserConfig(t, "[rules.lint]\nenabled = true\nannounce = false\n")
	withOnlyRule(t, blockingRule("lint", Finding{Message: "a"}))
	out, err := Decide(noteEvent())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "systemMessage") {
		t.Errorf("announce = false must leave the screen alone, got %s", out)
	}
	if !strings.Contains(out, `"permissionDecision":"deny"`) {
		t.Errorf("the deny itself must survive: %s", out)
	}
}

// Notes and a Display echo share systemMessage; the short notes lead.
func TestNotesLeadTheDisplayEcho(t *testing.T) {
	got := screenText([]string{noteLine("lint", "note one")}, "echoed bash output")
	if !strings.HasPrefix(got, "[ollie-hooks] lint: note one\n") ||
		!strings.HasSuffix(got, "echoed bash output") {
		t.Errorf("notes must lead the echo, got %q", got)
	}
}

func TestGateDenyAnnounces(t *testing.T) {
	writeUserConfig(t, "")
	got := decisionNotes(&Decision{Rule: "gate", Permission: PermissionDeny}, noteEvent())
	if len(got) != 1 || got[0] != "[ollie-hooks] gate: denied (Edit main.go)" {
		t.Errorf("deny should synthesize a line, got %v", got)
	}
	if notes := decisionNotes(&Decision{Rule: "gate", Permission: PermissionAllow}, noteEvent()); notes != nil {
		t.Errorf("an allow is the normal flow and earns no note, got %v", notes)
	}
}

func TestRewriteAnnouncesWhatChanged(t *testing.T) {
	writeUserConfig(t, "")
	in := mutationNotes(&Mutation{Rule: "env", UpdatedInput: map[string]any{}}, noteEvent())
	if len(in) != 1 || !strings.Contains(in[0], "rewrote the input of (Edit main.go)") {
		t.Errorf("input rewrite note wrong: %v", in)
	}
	out := mutationNotes(&Mutation{Rule: "env", UpdatedOutput: map[string]any{}}, noteEvent())
	if len(out) != 1 || !strings.Contains(out[0], "rewrote the output of (Edit main.go)") {
		t.Errorf("output rewrite note wrong: %v", out)
	}
}

func TestEventTargetDegradesWithoutAFile(t *testing.T) {
	bash := &Event{HookEventName: PreToolUse, ToolName: "Bash", ToolInput: []byte(`{"command":"ls"}`)}
	if got := eventTarget(bash); got != " (Bash)" {
		t.Errorf("no file_path should name just the tool, got %q", got)
	}
	if got := eventTarget(&Event{HookEventName: SessionStart}); got != "" {
		t.Errorf("no tool should cost the line nothing, got %q", got)
	}
}
