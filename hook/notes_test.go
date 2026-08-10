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

// The author decides what shows: a finding with a UserNote paints the screen,
// one without stays invisible to the user.
func TestUserNotePaintsTheScreen(t *testing.T) {
	writeUserConfig(t, "")
	withOnlyRule(t, blockingRule("lint",
		Finding{Message: "a", UserNote: "told the agent to fix 2 lint issues"}))
	out, err := Decide(noteEvent())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"systemMessage"`, "[ollie-hooks] lint: told the agent to fix 2 lint issues"} {
		if !strings.Contains(out, want) {
			t.Errorf("envelope missing %q: %s", want, out)
		}
	}
}

func TestNoUserNoteMeansNoScreenLine(t *testing.T) {
	writeUserConfig(t, "")
	withOnlyRule(t, blockingRule("lint", Finding{Message: "a"}, Finding{Message: "b"}))
	out, err := Decide(noteEvent())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "systemMessage") {
		t.Errorf("the framework must not synthesize a note the author never wrote: %s", out)
	}
	if !strings.Contains(out, `"permissionDecision":"deny"`) {
		t.Errorf("the deny itself must survive: %s", out)
	}
}

// lint advises rather than checks, and it is the poster child for notes: how
// the model hears a rule must not decide whether the user sees it fire.
func TestAdviceUserNoteAnnounces(t *testing.T) {
	writeUserConfig(t, "")
	withOnlyRule(t, Rule{
		ID: "lint", Events: []EventName{PostToolUse}, EnabledByDefault: true,
		Advise: func(context.Context, *Event) *Advice {
			return &Advice{Text: "golangci-lint reported 3 issues", UserNote: "told the agent to fix 3 issues"}
		},
	})
	out, err := Decide(&Event{HookEventName: PostToolUse, ToolName: "Edit"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"[ollie-hooks] lint: told the agent to fix 3 issues", `"additionalContext"`} {
		if !strings.Contains(out, want) {
			t.Errorf("advice envelope missing %q: %s", want, out)
		}
	}
}

// A severity downgrade to advisory reroutes the model channel, not the user's.
func TestAdvisoryFindingsKeepTheirNote(t *testing.T) {
	writeUserConfig(t, "[rules.lint]\nenabled = true\nseverity = \"advisory\"\n")
	withOnlyRule(t, blockingRule("lint",
		Finding{Message: "unquoted variable", UserNote: "told the agent to fix 1 issue"}))
	out, err := Decide(noteEvent())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "[ollie-hooks] lint: told the agent to fix 1 issue") {
		t.Errorf("advisory note lost: %s", out)
	}
	if strings.Contains(out, `"permissionDecision"`) {
		t.Errorf("an advisory must not block: %s", out)
	}
}

func TestAnnounceOffSilencesARule(t *testing.T) {
	writeUserConfig(t, "[rules.lint]\nenabled = true\nannounce = false\n")
	withOnlyRule(t, blockingRule("lint", Finding{Message: "a", UserNote: "noisy"}))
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
	got := screenText([]string{NoteLine("lint", "note one")}, "echoed bash output")
	if !strings.HasPrefix(got, "[ollie-hooks] lint: note one\n") ||
		!strings.HasSuffix(got, "echoed bash output") {
		t.Errorf("notes must lead the echo, got %q", got)
	}
}

func TestGateNoteIsAuthorControlled(t *testing.T) {
	writeUserConfig(t, "")
	got := decisionNotes(&Decision{Rule: "gate", Permission: PermissionDeny, UserNote: "denied the deploy"}, noteEvent())
	if len(got) != 1 || got[0] != "[ollie-hooks] gate: denied the deploy" {
		t.Errorf("a set UserNote should paint one line, got %v", got)
	}
	if notes := decisionNotes(&Decision{Rule: "gate", Permission: PermissionDeny}, noteEvent()); notes != nil {
		t.Errorf("no UserNote means no line, got %v", notes)
	}
}

func TestMutationNoteIsAuthorControlled(t *testing.T) {
	writeUserConfig(t, "")
	got := mutationNotes(&Mutation{Rule: "env", UpdatedInput: map[string]any{}, UserNote: "rewrote the command"}, noteEvent())
	if len(got) != 1 || got[0] != "[ollie-hooks] env: rewrote the command" {
		t.Errorf("a set UserNote should paint one line, got %v", got)
	}
	if notes := mutationNotes(&Mutation{Rule: "env", UpdatedInput: map[string]any{}}, noteEvent()); notes != nil {
		t.Errorf("no UserNote means no line, got %v", notes)
	}
}
