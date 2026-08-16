package hook

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// PrintWiring prints the selected host's hook configuration.
// Claude remains the default so existing scripts keep their behavior.
func PrintWiring(hosts ...Host) {
	WriteWiring(os.Stdout, selectedHost(hosts))
}

// WriteWiring renders hook configuration derived from the rule registry.
func WriteWiring(w io.Writer, host Host) {
	bin := binaryPath()
	if host == HostCodex {
		writeCodexWiring(w, bin)
		return
	}
	writeClaudeWiring(w, bin)
}

func writeClaudeWiring(w io.Writer, bin string) {
	_, _ = fmt.Fprintln(w, "# ~/.claude/settings.json hook entries (append to the existing arrays):")
	_, _ = fmt.Fprintln(w, "#")
	_, _ = fmt.Fprintln(w, "# The timeout is deliberately long. Every rule is already bounded")
	_, _ = fmt.Fprintln(w, "# in-process, and a killed process returns nothing.")
	_, _ = fmt.Fprintln(w)
	// Derived from the registry, not a fixed list: an event with no rules must
	// not be printed, or the settings grow an entry that does nothing.
	for _, event := range registeredEventsFor(HostClaude) {
		// Exec form ("args" present): the binary is spawned directly, so no
		// shell tokenisation of the path and no profile output corrupting stdout.
		_, _ = fmt.Fprintf(w, "%q: [{ \"matcher\": %q, \"hooks\": [{ \"type\": \"command\", \"command\": %q, \"args\": [], \"timeout\": %d }] }]\n",
			event, eventMatcher(event), bin, eventTimeout(event))
	}
}

func writeCodexWiring(w io.Writer, bin string) {
	type handler struct {
		Type          string `json:"type"`
		Command       string `json:"command"`
		Timeout       int    `json:"timeout"`
		StatusMessage string `json:"statusMessage"`
	}
	type group struct {
		Matcher string    `json:"matcher,omitempty"`
		Hooks   []handler `json:"hooks"`
	}
	config := struct {
		Description string                `json:"description"`
		Hooks       map[EventName][]group `json:"hooks"`
	}{
		Description: "ollie-hooks deterministic rule engine",
		Hooks:       map[EventName][]group{},
	}
	for _, event := range registeredEventsFor(HostCodex) {
		g := group{Hooks: []handler{{
			Type:          "command",
			Command:       commandPath(bin) + " hook codex",
			Timeout:       eventTimeoutFor(HostCodex, event),
			StatusMessage: "Running ollie-hooks",
		}}}
		if eventMatcher(event) != "" {
			g.Matcher = eventMatcher(event)
		}
		config.Hooks[event] = []group{g}
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(config)
}

func commandPath(path string) string {
	if strings.ContainsAny(path, " \t\"'") {
		return fmt.Sprintf("%q", path)
	}
	return path
}

// registeredEvents lists the hook events that actually have rules, in
// registration order so the printed wiring is stable between runs.
func registeredEvents() []EventName {
	var events []EventName
	for _, r := range registry {
		for _, e := range r.Events {
			if !slices.Contains(events, e) {
				events = append(events, e)
			}
		}
		// Guidance fires on SessionStart with no Events registration, so the
		// wiring must still run us there or it stays dead.
		if r.Guidance != nil && !slices.Contains(events, SessionStart) {
			events = append(events, SessionStart)
		}
	}
	return events
}

func registeredEventsFor(host Host) []EventName {
	var events []EventName
	for _, rule := range registry {
		for _, event := range rule.Events {
			if hostSupportsEvent(host, event) && !slices.Contains(events, event) {
				events = append(events, event)
			}
		}
		if rule.Guidance != nil && ruleSupportedByHost(rule, host) && !slices.Contains(events, SessionStart) {
			events = append(events, SessionStart)
		}
	}
	return events
}

func unsupportedEventsFor(host Host) []EventName {
	var events []EventName
	for _, event := range registeredEvents() {
		if !hostSupportsEvent(host, event) {
			events = append(events, event)
		}
	}
	return events
}

func selectedHost(hosts []Host) Host {
	if len(hosts) > 0 && hosts[0] == HostCodex {
		return HostCodex
	}
	return HostClaude
}

var codexEvents = map[EventName]bool{
	PreToolUse: true, PermissionRequest: true, PostToolUse: true,
	PreCompact: true, PostCompact: true, UserPromptSubmit: true,
	SubagentStop: true, Stop: true, SessionStart: true,
	SubagentStart: true, SessionEnd: true,
}

func hostSupportsEvent(host Host, event EventName) bool {
	return host != HostCodex || codexEvents[event]
}

// eventCeiling is the largest Timeout among rules on this event, clamped to the
// platform's own cap — a settings timeout above it RAISES the real budget, so

// binaryPath resolves this executable's install path for the wiring snippet,
// falling back to ~/bin/ollie-hooks (where make install puts it).
func binaryPath() string {
	if p, err := os.Executable(); err == nil {
		if resolved, err := filepath.EvalSymlinks(p); err == nil {
			return resolved
		}
		return p
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, "bin", "ollie-hooks")
	}
	return "ollie-hooks"
}
