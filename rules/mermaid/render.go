package mermaid

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/TheOutdoorProgrammer/ollie-hooks/hook"
)

const (
	mermaidFenceOpen  = "```mermaid"
	mermaidFenceClose = "```"
)

// renderSkip says why a fence was kept. The zero value means nothing skipped.
type renderSkip struct {
	empty  bool
	failed bool
	width  int // widest render line, set only when past WidthCap
}

// renderMermaid returns ASCII for a fence body, or "" plus the reason the
// render can't be trusted: unsupported diagram type, or wider than WidthCap.
func renderMermaid(ctx context.Context, body []string, cfg config) (string, renderSkip) {
	if strings.TrimSpace(strings.Join(body, "\n")) == "" {
		return "", renderSkip{empty: true}
	}
	// CommandContext, so an abandoned rule takes its renderer with it. This
	// fires once per streamed delta, and orphans would pile up fast.
	cmd := exec.CommandContext(ctx, cfg.Binary, "-f", "-")
	cmd.WaitDelay = time.Second
	cmd.Stdin = strings.NewReader(stripClassDef(body))
	raw, err := cmd.Output()
	if err != nil {
		return "", renderSkip{failed: true}
	}
	art := strings.TrimRight(string(raw), "\n")
	if art == "" {
		return "", renderSkip{failed: true}
	}
	widest := 0
	for line := range strings.SplitSeq(art, "\n") {
		// Runes, not bytes: box-drawing glyphs are 3 bytes each, so len()
		// overstates width ~3x and would reject renders that fit fine.
		if n := len([]rune(line)); n > widest {
			widest = n
		}
	}
	if widest > cfg.WidthCap {
		return "", renderSkip{width: widest}
	}
	return art, renderSkip{}
}

// skipNote is the one-line explanation under a kept fence. Without it, a
// skipped render is indistinguishable from the hook not running at all.
func skipNote(skip renderSkip, cfg config) string {
	switch {
	case skip.width > 0:
		return hook.NoteLine(RuleID, fmt.Sprintf("kept the fence, the render is %d columns and width_cap is %d",
			skip.width, cfg.WidthCap))
	case skip.failed:
		return hook.NoteLine(RuleID, cfg.Binary+" could not render this diagram, kept the fence")
	default:
		return ""
	}
}

// stripClassDef drops mermaid styling that ASCII cannot carry. A classDef line
// renders as a stray orphan box and pads every :::tagged node to match it.
func stripClassDef(body []string) string {
	kept := make([]string, 0, len(body))
	for _, line := range body {
		if strings.HasPrefix(strings.TrimSpace(line), "classDef") {
			continue
		}
		if i := strings.Index(line, ":::"); i >= 0 {
			line = line[:i]
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}
