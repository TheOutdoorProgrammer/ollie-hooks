package hook

import (
	"context"
	"os"
	"strings"
	"testing"
)

// TestMain clears the ambient XDG/plugin env so tests that fake $HOME resolve
// config and state under it, whatever the developer's own environment sets.
func TestMain(m *testing.M) {
	for _, v := range []string{"XDG_CONFIG_HOME", "XDG_STATE_HOME", "CLAUDE_PLUGIN_DATA"} {
		_ = os.Unsetenv(v)
	}
	os.Exit(m.Run())
}

// Display output rides a different JSON field per event, and picking the wrong
// one silently shows the user nothing.
func TestStopEnvelopeIsSystemMessage(t *testing.T) {
	out, err := respondDisplay("Stop", &DisplayContent{Text: "art"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"systemMessage":"art"`) {
		t.Errorf("Stop must emit systemMessage, got %s", out)
	}
	if strings.Contains(out, `"systemMessage":"\n`) {
		t.Error("systemMessage must not begin with whitespace — it gets dropped")
	}
}

func TestMessageDisplayEnvelopeIsDisplayContent(t *testing.T) {
	out, err := respondDisplay("MessageDisplay", &DisplayContent{Text: "art"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"displayContent":"art"`) {
		t.Errorf("MessageDisplay must emit displayContent, got %s", out)
	}
}

func TestSystemMessageNeverStartsWithWhitespace(t *testing.T) {
	got := systemMessageText("\n\nbody")
	if strings.HasPrefix(got, "\n") || strings.HasPrefix(got, " ") {
		t.Errorf("Claude Code drops a systemMessage starting with whitespace: %q", got)
	}
}

func TestPostToolUseEnvelopeIsSystemMessage(t *testing.T) {
	out, err := respondDisplay("PostToolUse", &DisplayContent{Text: "body"})
	if err != nil {
		t.Fatal(err)
	}
	// A rule's own header already starts the text, so no label is prepended.
	if !strings.Contains(out, `"systemMessage":"body"`) {
		t.Errorf("want systemMessage carrying the text verbatim, got %s", out)
	}
}

// A findings block and an echo are independent: the model reads the reason, the
// user reads the systemMessage, and neither may suppress the other.
func TestEchoSurvivesAlongsideFindings(t *testing.T) {
	out, err := respond(&Event{HookEventName: PostToolUse}, []Finding{{Rule: "lint", Message: "bad"}}, "echoed", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"decision":"block"`, `"systemMessage":`, "echoed"} {
		if !strings.Contains(out, want) {
			t.Errorf("envelope missing %q: %s", want, out)
		}
	}
}

// Advice is context, not a violation, so it must survive alongside a block:
// the model reads the reason AND the context.
func TestAdviceRidesAlongsideABlock(t *testing.T) {
	out, err := respond(&Event{HookEventName: PostToolUse}, []Finding{{Rule: "r", Message: "bad"}}, "", "[lint] a note")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"decision":"block"`, `"additionalContext"`, "a note"} {
		if !strings.Contains(out, want) {
			t.Errorf("envelope missing %q: %s", want, out)
		}
	}
}

func TestAdviceAloneEmitsNoDecision(t *testing.T) {
	out, err := respondPassive("PostToolUse", "", "[lint] just context")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, `"decision"`) {
		t.Errorf("advice alone must not block: %s", out)
	}
	if !strings.Contains(out, "just context") {
		t.Errorf("advice text missing: %s", out)
	}
}

// Every rule's advice is delivered, so joining must not drop any of them.
func TestJoinAdviceKeepsEveryRule(t *testing.T) {
	got := joinAdvice([]Advice{{Rule: "a", Text: "first"}, {Rule: "b", Text: "second"}})
	for _, want := range []string{"[a]", "first", "[b]", "second"} {
		if !strings.Contains(got, want) {
			t.Errorf("joined advice missing %q: %q", want, got)
		}
	}
	if joinAdvice(nil) != "" {
		t.Error("no advice must produce no text")
	}
}

// Guidance reaches the model exactly once, as SessionStart additionalContext;
// the rule's own events must not repeat it.
func TestGuidanceArrivesAtSessionStart(t *testing.T) {
	writeUserConfig(t, "")
	withOnlyRule(t, Rule{
		ID: "guide", Events: []EventName{MessageDisplay}, EnabledByDefault: true,
		Display:  func(context.Context, *Event) *DisplayContent { return nil },
		Guidance: func() string { return "fences render as ASCII" },
	})
	out, err := Decide(&Event{HookEventName: SessionStart})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"additionalContext"`, "[guide]", "fences render as ASCII"} {
		if !strings.Contains(out, want) {
			t.Errorf("SessionStart envelope missing %q: %s", want, out)
		}
	}
	out, err = Decide(&Event{HookEventName: PreToolUse, ToolName: "Bash"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "fences render as ASCII") {
		t.Errorf("guidance must not repeat outside SessionStart: %s", out)
	}
}

// Stop used to short-circuit into the display path, so a Check rule registered
// on it ran never — silently, forever.
func TestStopChecksActuallyRun(t *testing.T) {
	withOnlyRule(t, Rule{
		ID: "stop-check", Events: []EventName{Stop}, EnabledByDefault: true,
		Check: func(context.Context, *Event) []Finding {
			return []Finding{{Message: "the tree is dirty"}}
		},
	})
	writeUserConfig(t, "")

	out, err := Decide(&Event{HookEventName: "Stop"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "the tree is dirty") {
		t.Errorf("a Check on Stop must reach the envelope, got %q", out)
	}
	if !strings.Contains(out, `"decision":"block"`) {
		t.Errorf("Stop blocks through the top-level decision, got %q", out)
	}
}

// Blocking a prompt must not reprint the prompt we refused to send.
func TestBlockedPromptIsSuppressed(t *testing.T) {
	out, err := respond(&Event{HookEventName: UserPromptSubmit}, []Finding{{Rule: "r", Message: "nope"}}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"suppressOriginalPrompt":true`) {
		t.Errorf("want suppressOriginalPrompt on a blocked prompt, got %q", out)
	}
}

func TestBlockedCodexPromptOmitsUnsupportedSuppression(t *testing.T) {
	ev := &Event{HookEventName: UserPromptSubmit, Model: "gpt-5"}
	out, err := respond(ev, []Finding{{Rule: "r", Message: "nope"}}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "suppressOriginalPrompt") {
		t.Errorf("Codex rejects Claude-only prompt suppression: %s", out)
	}
	if !strings.Contains(out, `"decision":"block"`) {
		t.Errorf("Codex prompt must still be blocked: %s", out)
	}
}

func TestCodexPreToolRewriteExplicitlyAllowsUpdatedInput(t *testing.T) {
	ev := &Event{HookEventName: PreToolUse, Model: "gpt-5"}
	out, err := respondRewrite(ev, &Mutation{UpdatedInput: map[string]any{"command": "safe"}}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"permissionDecision":"allow"`, `"updatedInput"`} {
		if !strings.Contains(out, want) {
			t.Errorf("Codex rewrite missing %s: %s", want, out)
		}
	}
}

func TestCodexPostToolRewriteWithholdsUnsafeResult(t *testing.T) {
	ev := &Event{HookEventName: PostToolUse, Model: "gpt-5"}
	mutation := &Mutation{
		Rule:          "secret-redact",
		UpdatedOutput: map[string]any{"output": "redacted"},
		Note:          "credentials were removed",
	}
	out, err := respondRewrite(ev, mutation, "", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"continue":false`, "withheld", "credentials were removed"} {
		if !strings.Contains(out, want) {
			t.Errorf("Codex fallback missing %q: %s", want, out)
		}
	}
	if strings.Contains(out, "updatedToolOutput") {
		t.Errorf("Codex does not support updatedToolOutput: %s", out)
	}
}

// A Gate that allows a call must not swallow what every other rule produced for
// the same event. Advisory findings and screen echo used to vanish the moment
// any gate returned a decision, including a plain allow.
func TestGateKeepsAdviceAndEcho(t *testing.T) {
	out, err := respondDecision(PreToolUse,
		&Decision{Permission: "allow", Reason: "fine"}, "on screen", "for the model")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"permissionDecision":"allow"`,
		`"systemMessage":"on screen"`,
		`"additionalContext":"for the model"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %s in %q", want, out)
		}
	}
}

// End-to-end through Decide, which is where the drop actually happened: the
// helpers were fine in isolation and the seam between them was not.
func TestDecideKeepsAdvisoriesWhenAGateAllows(t *testing.T) {
	writeUserConfig(t, `
[rules.gate-demo]
enabled = true

[rules.advice-demo]
enabled = true
`)
	saved := registry
	t.Cleanup(func() { registry = saved })
	registry = []Rule{
		{
			ID: "advice-demo", Events: []EventName{PreToolUse}, EnabledByDefault: true,
			Advise: func(context.Context, *Event) *Advice {
				return &Advice{Text: "worth knowing"}
			},
		},
		{
			ID: "gate-demo", Events: []EventName{PreToolUse}, EnabledByDefault: true,
			Gate: func(context.Context, *Event) *Decision {
				return &Decision{Permission: "allow", Reason: "ok"}
			},
		},
	}

	out, err := Decide(&Event{HookEventName: PreToolUse, ToolName: "Bash"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "worth knowing") {
		t.Errorf("advice was dropped when a gate allowed the call: %q", out)
	}
}

// Decide is the one place the winner among competing verbs is settled, yet only
// the gate-keeps-advice seam runs end-to-end today. PreToolUse accepts Check,
// Rewrite, Gate and Advise, so every combination here is a real contest.
func TestDecidePrecedence(t *testing.T) {
	denyCheck := Rule{
		ID: "prec-check", Events: []EventName{PreToolUse}, EnabledByDefault: true,
		Check: func(context.Context, *Event) []Finding {
			return []Finding{{Message: "check-denied"}}
		},
	}
	allowGate := Rule{
		ID: "prec-gate", Events: []EventName{PreToolUse}, EnabledByDefault: true,
		Gate: func(context.Context, *Event) *Decision {
			return &Decision{Permission: PermissionAllow, Reason: "gate-allowed"}
		},
	}
	rewrite := Rule{
		ID: "prec-rewrite", Events: []EventName{PreToolUse}, EnabledByDefault: true,
		Rewrite: func(context.Context, *Event) *Mutation {
			return &Mutation{UpdatedInput: map[string]any{"command": "rewritten"}}
		},
	}
	advise := Rule{
		ID: "prec-advise", Events: []EventName{PreToolUse}, EnabledByDefault: true,
		Advise: func(context.Context, *Event) *Advice {
			return &Advice{Text: "advised-context"}
		},
	}

	cases := []struct {
		name    string
		rules   []Rule
		want    []string
		notWant []string
	}{
		{
			name:    "check deny beats a gate that would allow",
			rules:   []Rule{allowGate, denyCheck},
			want:    []string{`"permissionDecision":"deny"`, "check-denied"},
			notWant: []string{"gate-allowed"},
		},
		{
			name:    "gate beats a rewrite",
			rules:   []Rule{rewrite, allowGate},
			want:    []string{`"permissionDecision":"allow"`},
			notWant: []string{"updatedInput", "rewritten"},
		},
		{
			name:  "a rewrite lands when nothing outranks it",
			rules: []Rule{rewrite},
			want:  []string{`"updatedInput"`, "rewritten"},
		},
		{
			name:  "advice rides alongside a check block",
			rules: []Rule{advise, denyCheck},
			want: []string{
				`"permissionDecision":"deny"`, "check-denied",
				`"additionalContext"`, "advised-context",
			},
		},
		{
			name:    "advice alone neither blocks nor rewrites",
			rules:   []Rule{advise},
			want:    []string{`"additionalContext"`, "advised-context"},
			notWant: []string{`"permissionDecision"`, "updatedInput"},
		},
		{
			name:    "check outranks gate and rewrite, advice still rides",
			rules:   []Rule{advise, rewrite, allowGate, denyCheck},
			want:    []string{`"permissionDecision":"deny"`, "check-denied", "advised-context"},
			notWant: []string{"gate-allowed", "rewritten"},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			writeUserConfig(t, "")
			saved := registry
			t.Cleanup(func() { registry = saved })
			registry = c.rules

			out, err := Decide(&Event{HookEventName: PreToolUse, ToolName: "Bash"})
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range c.want {
				if !strings.Contains(out, w) {
					t.Errorf("want %q in %q", w, out)
				}
			}
			for _, nw := range c.notWant {
				if strings.Contains(out, nw) {
					t.Errorf("did not want %q in %q", nw, out)
				}
			}
		})
	}
}

// PermissionRequest reads decision.behavior, not permissionDecision, and its
// deny reason is decision.message. Emitting the PreToolUse shape here is not a
// no-op: a session that cannot prompt denies anything left undecided.
func TestPermissionRequestUsesItsOwnShape(t *testing.T) {
	out, err := respondDecision(PermissionRequest,
		&Decision{Permission: PermissionDeny, Reason: "not allowed"}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"hookEventName":"PermissionRequest"`,
		`"decision":{`,
		`"behavior":"deny"`,
		`"message":"not allowed"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %s in %q", want, out)
		}
	}
	for _, unwanted := range []string{"permissionDecision", "additionalContext"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("%s is not read on this event, got %q", unwanted, out)
		}
	}
}

func TestPermissionRequestNestsUpdatedInput(t *testing.T) {
	out, err := respondDecision(PermissionRequest, &Decision{
		Permission:   PermissionAllow,
		UpdatedInput: map[string]any{"command": "npm run lint"},
	}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	// One level deeper than PreToolUse, inside the decision object.
	if !strings.Contains(out, `"decision":{"behavior":"allow","updatedInput":{"command":"npm run lint"}}`) {
		t.Errorf("updatedInput must nest inside decision, got %q", out)
	}
}

func TestElicitationUsesAnAction(t *testing.T) {
	out, err := respondDecision(Elicitation, &Decision{
		Permission: ActionAccept,
		Content:    map[string]any{"username": "alice"},
	}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"action":"accept"`, `"content":{"username":"alice"}`} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %s in %q", want, out)
		}
	}
	if strings.Contains(out, "permissionDecision") {
		t.Errorf("elicitation does not read permissionDecision, got %q", out)
	}
}

// A verdict the event cannot express must be an error. Claude Code drops the
// field, and on PermissionRequest a dropped decision reads as a denial.
func TestDecisionRejectsAVerdictTheEventCannotExpress(t *testing.T) {
	cases := []struct {
		event EventName
		verb  string
	}{
		{PermissionRequest, PermissionAsk}, // allow/deny only here
		{PermissionRequest, ActionAccept},  // wrong vocabulary entirely
		{Elicitation, PermissionAllow},     // needs accept/decline/cancel
		{PreToolUse, "Deny"},               // capitalised: silently garbage
		{PostToolUse, PermissionAllow},     // no gate envelope at all
	}
	for _, c := range cases {
		if _, err := respondDecision(c.event, &Decision{Permission: c.verb}, "", ""); err == nil {
			t.Errorf("%s with %q should be rejected", c.event, c.verb)
		}
	}
}
