package mermaid

import (
	"fmt"

	"github.com/TheOutdoorProgrammer/ollie-hooks/hook"
)

// RuleID is the registry ID and the [rules.<id>] config section name.
const RuleID = "mermaid-stream"

// Register adds the rule to the registry. MessageDisplay fires once per
// streamed delta, so this is the hottest rule in the set.
func Register() {
	hook.Register(hook.Rule{
		ID:          RuleID,
		Description: "Render mermaid fences as terminal ASCII, inline while text streams",
		Doc: "It renders while the message is still streaming, so the diagram shows up " +
			"in place rather than arriving after the text it belongs to.\n" +
			"Claude Code's `verbose` setting has to be off. Verbose prints the original " +
			"text, which makes this look like it is doing nothing. That trips people up " +
			"more than anything else here.\n" +
			"Only `graph` and `flowchart`, `sequenceDiagram` and `erDiagram` parse at " +
			"all. Anything else, or anything wider than `width_cap`, keeps its fence " +
			"plus a one-line note naming the reason, so a skipped render never looks " +
			"like a dead hook.\n" +
			"At session start the rule also tells the model these limits " +
			"(`session_guidance`), so diagrams arrive drawn to fit.",
		Events: []hook.EventName{hook.MessageDisplay},
		Config: defaultConfig(),
		// Declare the renderer, so a missing mermaid-ascii is reported by doctor
		// and skips the rule with a trace instead of silently rendering nothing.
		Binaries: func() []hook.Binary {
			return []hook.Binary{{
				Bin:     loadConfig().Binary,
				Install: "go install github.com/AlexanderGrooff/mermaid-ascii@latest",
			}}
		},
		Display:  displayMermaidStream,
		Guidance: guidance,
	})
}

// guidance tells the model at session start how to draw a diagram that will
// actually render, so the width cap stops being discovered the hard way.
func guidance() string {
	cfg := loadConfig()
	if !cfg.SessionGuidance {
		return ""
	}
	return fmt.Sprintf("Mermaid fences in this terminal render as ASCII art in place. "+
		"Only graph/flowchart, sequenceDiagram and erDiagram render; a render wider than "+
		"%d columns is skipped and the fence stays plain text. Renders stay narrow with "+
		"short node labels, TD orientation past about 4 nodes, and no <br/> or HTML "+
		"inside labels.", cfg.WidthCap)
}
