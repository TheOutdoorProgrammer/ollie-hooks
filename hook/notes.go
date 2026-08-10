package hook

// Rule notes are the one-line screen trail a fired rule leaves. Without one,
// an acting rule is indistinguishable from a hook that never ran.

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// notePrefix marks every rule note on screen, so hook output is never
// mistaken for the assistant's own text.
const notePrefix = "[ollie-hooks]"

func noteLine(rule, text string) string {
	return notePrefix + " " + rule + ": " + text
}

// screenText joins rule notes with a Display echo into one systemMessage.
// Notes lead: they are one line each, and an echo can be a whole Bash output.
func screenText(notes []string, echo string) string {
	joined := strings.Join(notes, "\n")
	switch {
	case joined == "":
		return echo
	case echo == "":
		return joined
	default:
		return joined + "\n" + echo
	}
}

// findingNotes synthesizes one line per rule that produced findings, in
// first-seen order. A rule's own UserNotes replace its default line.
func findingNotes(findings []Finding, ev *Event) []string {
	var order []string
	byRule := map[string][]Finding{}
	for _, f := range findings {
		if _, seen := byRule[f.Rule]; !seen {
			order = append(order, f.Rule)
		}
		byRule[f.Rule] = append(byRule[f.Rule], f)
	}
	var lines []string
	for _, rule := range order {
		lines = append(lines, ruleNoteLines(rule, byRule[rule], ev)...)
	}
	return lines
}

// ruleNoteLines is one rule's screen lines for the findings it fired: its own
// UserNotes, or one synthesized default. Advisory and blocking findings share
// it, so a severity downgrade never costs the user the trail.
func ruleNoteLines(rule string, fired []Finding, ev *Event) []string {
	if !RuleAnnounce(rule) {
		return nil
	}
	if custom := userNotes(fired); len(custom) > 0 {
		lines := make([]string, 0, len(custom))
		for _, n := range custom {
			lines = append(lines, noteLine(rule, n))
		}
		return lines
	}
	n := len(fired)
	noun := "findings"
	if n == 1 {
		noun = "finding"
	}
	return []string{noteLine(rule, fmt.Sprintf("sent the agent %d %s%s", n, noun, eventTarget(ev)))}
}

// userNotes collects a rule's distinct non-empty UserNotes, keeping order.
func userNotes(findings []Finding) []string {
	var out []string
	for _, f := range findings {
		n := strings.TrimSpace(f.UserNote)
		if n == "" || slices.Contains(out, n) {
			continue
		}
		out = append(out, n)
	}
	return out
}

// decisionNotes is the screen line for a gate verdict. Only a deny (or its
// elicitation cousins) earns one: an allow is the normal flow happening.
func decisionNotes(d *Decision, ev *Event) []string {
	if !RuleAnnounce(d.Rule) {
		return nil
	}
	if n := strings.TrimSpace(d.UserNote); n != "" {
		return []string{noteLine(d.Rule, n)}
	}
	switch d.Permission {
	case PermissionDeny:
		return []string{noteLine(d.Rule, "denied"+eventTarget(ev))}
	case ActionDecline:
		return []string{noteLine(d.Rule, "declined the elicitation")}
	case ActionCancel:
		return []string{noteLine(d.Rule, "cancelled the elicitation")}
	}
	return nil
}

// mutationNotes is the screen line for a rewrite, named by what changed.
func mutationNotes(m *Mutation, ev *Event) []string {
	if !RuleAnnounce(m.Rule) {
		return nil
	}
	if n := strings.TrimSpace(m.UserNote); n != "" {
		return []string{noteLine(m.Rule, n)}
	}
	what := "input"
	if m.UpdatedOutput != nil {
		what = "output"
	}
	return []string{noteLine(m.Rule, "rewrote the "+what+" of"+eventTarget(ev))}
}

// eventTarget names what a rule acted on: the tool, plus the file's basename
// when the input carries one. Leading space included, so a target-less event
// costs the line nothing.
func eventTarget(ev *Event) string {
	if ev == nil || ev.ToolName == "" {
		return ""
	}
	var in struct {
		FilePath string `json:"file_path"`
	}
	if err := json.Unmarshal(ev.ToolInput, &in); err == nil && in.FilePath != "" {
		return " (" + ev.ToolName + " " + filepath.Base(in.FilePath) + ")"
	}
	return " (" + ev.ToolName + ")"
}
