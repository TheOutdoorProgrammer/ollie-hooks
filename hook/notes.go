package hook

// Rule notes are the one-line screen trail a rule chooses to leave. The author
// decides: a result with no UserNote shows nothing, one with a UserNote shows
// it. The framework only formats and delivers.

import (
	"slices"
	"strings"
)

// UserNote is one screen line a rule attaches to a result. The zero value
// shows nothing.
type UserNote struct {
	// System pins the note to the event's own envelope via systemMessage:
	// visible even under verbose, framed by the harness's "<Event> says:".
	// Off, notes queue and paint atop the session's next streamed message.
	System bool `json:"system,omitempty"`
	// Note is the line itself; empty means no note.
	Note string `json:"note,omitempty"`
}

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

// noteLines is one event's screen lines, split by destination.
type noteLines struct {
	Queued []string // paint atop the next streamed message
	System []string // pinned to this event's envelope
}

// adaptToHost pins queued notes when the host has no streamed-display event.
// Otherwise those notes would wait forever in state the host can never drain.
func (l *noteLines) adaptToHost(host Host) {
	if host != HostCodex {
		return
	}
	for _, line := range l.Queued {
		if !slices.Contains(l.System, line) {
			l.System = append(l.System, line)
		}
	}
	l.Queued = nil
}

// add formats a rule's notes into their streams, deduplicating within the
// event. The author's System flag places a note; the user's [rules.<id>]
// config outranks it: announce mutes, notes = "system"/"display" relocates.
func (l *noteLines) add(rule string, notes ...UserNote) {
	for _, n := range notes {
		text := strings.TrimSpace(n.Note)
		if text == "" || !RuleAnnounce(rule) {
			continue
		}
		system := n.System
		if s, forced := RuleNotesPlacement(rule); forced {
			system = s
		}
		line := NoteLine(rule, text)
		dst := &l.Queued
		if system {
			dst = &l.System
		}
		if !slices.Contains(*dst, line) {
			*dst = append(*dst, line)
		}
	}
}

// merge folds another split into this one, keeping order and dedup.
func (l *noteLines) merge(other noteLines) {
	for _, line := range other.Queued {
		if !slices.Contains(l.Queued, line) {
			l.Queued = append(l.Queued, line)
		}
	}
	for _, line := range other.System {
		if !slices.Contains(l.System, line) {
			l.System = append(l.System, line)
		}
	}
}

// findingNotes collects the UserNotes of findings, grouped per rule in
// first-seen order. Advisory and blocking findings share it, so a severity
// downgrade never costs the user the trail.
func findingNotes(findings []Finding) noteLines {
	var lines noteLines
	for _, f := range findings {
		lines.add(f.Rule, f.UserNotes...)
	}
	return lines
}

// adviceNotes collects the UserNotes advise rules attached to their advice.
func adviceNotes(advice []Advice) noteLines {
	var lines noteLines
	for _, a := range advice {
		lines.add(a.Rule, a.UserNotes...)
	}
	return lines
}

// systemNotesText leads the envelope's systemMessage with the notes, after a
// newline so the harness's "<Event> says:" framing sits on its own line above
// them (respondDecide's ↓ guard keeps the platform from dropping it).
func systemNotesText(system []string, echo string) string {
	if len(system) == 0 {
		return echo
	}
	block := "\n" + strings.Join(system, "\n")
	if echo == "" {
		return block
	}
	return block + "\n" + echo
}
