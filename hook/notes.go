package hook

// Rule notes are the one-line screen trail a rule chooses to leave. The author
// decides: a result with no UserNote shows nothing, one with a UserNote shows
// it. The framework only formats and delivers.

import (
	"slices"
	"strings"
)

// notePrefix marks every rule note on screen, so hook output is never
// mistaken for the assistant's own text.
const notePrefix = "[ollie-hooks]"

// NoteLine formats one screen note. Exported so a Display rule writing notes
// into its own output (mermaid-stream's skip note) looks like every other one.
func NoteLine(rule, text string) string {
	return notePrefix + " " + rule + ": " + text
}

// pendingNotesID namespaces the framework's own state bucket: notes born on
// tool events wait here for the next MessageDisplay delta to paint them.
const pendingNotesID = "pending-notes"

type pendingNotes struct {
	Lines []string `json:"lines"`
}

// queueNotes stores lines for the session's next streamed message. Notes ride
// displayContent rather than systemMessage, whose "<Event> says:" framing the
// harness adds and no hook can remove; the queue bridges the two events.
func queueNotes(sessionID string, lines []string) {
	if len(lines) == 0 || sessionID == "" {
		return
	}
	store := RuleState(pendingNotesID).Scoped(sessionID)
	p := &pendingNotes{}
	store.Load(p)
	p.Lines = append(p.Lines, lines...)
	_ = store.Save(p)
}

// flushNotes drains the session's queued notes, once.
func flushNotes(sessionID string) []string {
	if sessionID == "" {
		return nil
	}
	store := RuleState(pendingNotesID).Scoped(sessionID)
	p := &pendingNotes{}
	if !store.Load(p) {
		return nil
	}
	store.Clear()
	return p.Lines
}

// findingNotes collects the UserNotes of blocking findings, grouped per rule
// in first-seen order.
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

// ruleNoteLines is one rule's screen lines: its findings' distinct UserNotes,
// nothing synthesized. Advisory and blocking findings share it, so a severity
// downgrade never costs the user the trail.
func ruleNoteLines(rule string, fired []Finding, _ *Event) []string {
	if !RuleAnnounce(rule) {
		return nil
	}
	var lines []string
	for _, n := range userNotes(fired) {
		lines = append(lines, NoteLine(rule, n))
	}
	return lines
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

// adviceNotes collects the UserNotes advise rules attached to their advice.
func adviceNotes(advice []Advice) []string {
	var lines []string
	for _, a := range advice {
		n := strings.TrimSpace(a.UserNote)
		if n == "" || !RuleAnnounce(a.Rule) {
			continue
		}
		lines = append(lines, NoteLine(a.Rule, n))
	}
	return lines
}

// decisionNotes is a gate's screen line, shown only when the author set one.
func decisionNotes(d *Decision, _ *Event) []string {
	n := strings.TrimSpace(d.UserNote)
	if n == "" || !RuleAnnounce(d.Rule) {
		return nil
	}
	return []string{NoteLine(d.Rule, n)}
}

// mutationNotes is a rewrite's screen line, shown only when the author set one.
func mutationNotes(m *Mutation, _ *Event) []string {
	n := strings.TrimSpace(m.UserNote)
	if n == "" || !RuleAnnounce(m.Rule) {
		return nil
	}
	return []string{NoteLine(m.Rule, n)}
}
