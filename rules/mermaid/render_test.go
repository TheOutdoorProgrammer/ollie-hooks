package mermaid

import (
	"context"
	"os/exec"
	"strings"
	"testing"

	"github.com/TheOutdoorProgrammer/ollie-hooks/hook"
	"github.com/TheOutdoorProgrammer/ollie-hooks/hook/hooktest"
)

func requireMermaidASCII(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath(defaultConfig().Binary); err != nil {
		hooktest.RequireBinary(t, defaultConfig().Binary)
		return
	}
}

func TestRenderMermaidProducesASCII(t *testing.T) {
	requireMermaidASCII(t)
	art, skip := renderMermaid(context.Background(), []string{"graph LR", "  A[start] --> B[end]"}, defaultConfig())
	if art == "" {
		t.Fatal("want a render, got empty")
	}
	if skip != (renderSkip{}) {
		t.Errorf("a good render must report no skip, got %+v", skip)
	}
	for _, want := range []string{"start", "end", "┌"} {
		if !strings.Contains(art, want) {
			t.Errorf("render missing %q:\n%s", want, art)
		}
	}
}

func TestRenderMermaidSkipsUnsupportedDiagram(t *testing.T) {
	requireMermaidASCII(t)
	art, skip := renderMermaid(context.Background(), []string{"stateDiagram-v2", "  [*] --> Idle"}, defaultConfig())
	if art != "" {
		t.Errorf("unsupported diagram should yield nothing, got:\n%s", art)
	}
	if !skip.failed {
		t.Errorf("unsupported diagram must report failed, got %+v", skip)
	}
}

func TestRenderMermaidSkipsOverWideDiagram(t *testing.T) {
	requireMermaidASCII(t)
	cfg := defaultConfig()
	cfg.WidthCap = 5
	art, skip := renderMermaid(context.Background(), []string{"graph LR", "  A[wide] --> B[wider]"}, cfg)
	if art != "" {
		t.Errorf("over-cap render should be dropped, got:\n%s", art)
	}
	if skip.width <= cfg.WidthCap {
		t.Errorf("skip must carry the measured width past the cap, got %+v", skip)
	}
}

func TestRenderMermaidIgnoresEmptyBody(t *testing.T) {
	art, skip := renderMermaid(context.Background(), []string{"", "   "}, defaultConfig())
	if art != "" {
		t.Errorf("empty body should yield nothing, got %q", art)
	}
	if !skip.empty {
		t.Errorf("empty body must report empty, got %+v", skip)
	}
}

func TestRenderMermaidSurvivesMissingBinary(t *testing.T) {
	cfg := defaultConfig()
	cfg.Binary = "definitely-not-a-real-binary-xyzzy"
	art, skip := renderMermaid(context.Background(), []string{"graph LR", "  A-->B"}, cfg)
	if art != "" {
		t.Errorf("a missing binary must degrade to empty, got %q", art)
	}
	if !skip.failed {
		t.Errorf("a missing binary must report failed, got %+v", skip)
	}
}

func TestSkipNoteExplainsTheReason(t *testing.T) {
	cfg := defaultConfig()
	wide := skipNote(renderSkip{width: 175}, cfg)
	for _, want := range []string{"[ollie-hooks] mermaid-stream:", "175 columns", "width_cap is 120"} {
		if !strings.Contains(wide, want) {
			t.Errorf("width note missing %q: %q", want, wide)
		}
	}
	failed := skipNote(renderSkip{failed: true}, cfg)
	if !strings.Contains(failed, "could not render") || !strings.Contains(failed, "[ollie-hooks]") {
		t.Errorf("failure note should carry the prefix and say the renderer gave up, got %q", failed)
	}
	if got := skipNote(renderSkip{empty: true}, cfg); got != "" {
		t.Errorf("an empty fence earns no note, got %q", got)
	}
	if got := skipNote(renderSkip{}, cfg); got != "" {
		t.Errorf("no skip means no note, got %q", got)
	}
}

func TestStripClassDefRemovesStylingOnly(t *testing.T) {
	got := stripClassDef([]string{
		"graph LR",
		"  A[Alpha]:::hot --> B[Beta]",
		"  classDef hot fill:#ff5555",
	})
	if strings.Contains(got, "classDef") || strings.Contains(got, ":::") {
		t.Errorf("styling survived: %q", got)
	}
	if !strings.Contains(got, "A[Alpha]") {
		t.Errorf("node label lost: %q", got)
	}
}

// enabled belongs to the framework, so this has to go through the registry —
// calling the rule directly would bypass the thing under test.
func TestMermaidRespectsDisabled(t *testing.T) {
	hooktest.Config(t, RuleID, "enabled = false")
	ev := hooktest.MessageDisplay("s", "m", "```mermaid\ngraph LR\n A-->B\n```\n", true)
	if dc := hook.RunDisplays(ev); dc != nil {
		t.Errorf("enabled=false must disable the rule, got %q", dc.Text)
	}
}

func TestGuidanceCarriesTheConfiguredCap(t *testing.T) {
	hooktest.Config(t, RuleID, "width_cap = 90")
	got := guidance()
	if !strings.Contains(got, "90 columns") {
		t.Errorf("guidance must quote the live cap, got %q", got)
	}
}

func TestGuidanceRespectsSessionGuidanceOff(t *testing.T) {
	hooktest.Config(t, RuleID, "session_guidance = false")
	if got := guidance(); got != "" {
		t.Errorf("session_guidance = false must silence guidance, got %q", got)
	}
}
