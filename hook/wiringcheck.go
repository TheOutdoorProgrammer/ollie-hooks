package hook

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

// WiringDrift is the set of events the registry needs but settings.json does
// not run ollie-hooks on. A missing event fires no rules, so a rule added on a
// fresh event stays dead until settings are rewired.
type WiringDrift struct {
	Host          Host
	SettingsPath  string
	SettingsFound bool
	// Missing are events carrying rules that settings does not run ollie-hooks
	// on, in registration order.
	Missing []EventName
	// Unsupported are registered events this host cannot emit.
	// They are informational because no valid wiring could enable them.
	Unsupported []EventName
}

// Clean reports no drift: every event with rules is wired.
func (d WiringDrift) Clean() bool { return len(d.Missing) == 0 }

// CheckWiring diffs the registry's needed events against settings.json and
// reports which are unwired. A settings file that is absent or unreadable
// counts as nothing wired, so every needed event is reported.
func CheckWiring(hosts ...Host) WiringDrift {
	host := selectedHost(hosts)
	path := claudeSettingsPath()
	wired, found := wiredEvents(path)
	if host == HostCodex {
		path = codexHooksPath()
		wired, found = codexWiredEvents()
	}
	d := WiringDrift{
		Host: host, SettingsPath: path, SettingsFound: found,
		Unsupported: unsupportedEventsFor(host),
	}
	for _, e := range registeredEventsFor(host) {
		if !wired[e] {
			d.Missing = append(d.Missing, e)
		}
	}
	return d
}

func codexConfigDir() string {
	if d := os.Getenv("CODEX_HOME"); d != "" {
		return d
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".codex")
}

func codexHooksPath() string { return filepath.Join(codexConfigDir(), "hooks.json") }

func codexWiredEvents() (map[EventName]bool, bool) {
	dir := codexConfigDir()
	if dir == "" {
		return nil, false
	}
	wired := map[EventName]bool{}
	found := false
	if events, ok := wiredEvents(filepath.Join(dir, "hooks.json")); ok {
		mergeWiredEvents(wired, events)
		found = true
	}
	if events, ok := wiredEventsTOML(filepath.Join(dir, "config.toml")); ok {
		mergeWiredEvents(wired, events)
		found = true
	}
	return wired, found
}

func mergeWiredEvents(dst, src map[EventName]bool) {
	for event := range src {
		dst[event] = true
	}
}

func wiredEventsTOML(path string) (map[EventName]bool, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	var s struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Command string `toml:"command"`
			} `toml:"hooks"`
		} `toml:"hooks"`
	}
	if _, err := toml.Decode(string(data), &s); err != nil {
		return nil, false
	}
	wired := map[EventName]bool{}
	for event, entries := range s.Hooks {
		for _, entry := range entries {
			for _, h := range entry.Hooks {
				if invokesOllieHooks(h.Command) {
					wired[EventName(event)] = true
				}
			}
		}
	}
	return wired, true
}

// claudeSettingsPath is where Claude Code keeps its hook wiring.
// CLAUDE_CONFIG_DIR overrides the default so a test can point it somewhere
// disposable, the same way the real harness relocates its config.
func claudeSettingsPath() string {
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		return filepath.Join(d, "settings.json")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".claude", "settings.json")
}

// wiredEvents reads settings.json and returns the events whose hooks invoke
// ollie-hooks. found is false when the file is missing or unparseable, which
// callers treat as nothing wired rather than an error.
func wiredEvents(path string) (map[EventName]bool, bool) {
	if path == "" {
		return nil, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	var s struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Command string `json:"command"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, false
	}
	wired := map[EventName]bool{}
	for event, entries := range s.Hooks {
		for _, entry := range entries {
			for _, h := range entry.Hooks {
				if invokesOllieHooks(h.Command) {
					wired[EventName(event)] = true
				}
			}
		}
	}
	return wired, true
}

// invokesOllieHooks reports whether a settings command runs this binary. The
// command may carry arguments, so the binary name is matched as a whole token,
// not a substring that "ollie-hooks-helper" would also satisfy.
func invokesOllieHooks(command string) bool {
	tokens, err := splitCommand(command)
	if err != nil {
		tokens = strings.Fields(command)
	}
	for _, tok := range tokens {
		if filepath.Base(tok) == appName {
			return true
		}
	}
	return false
}

// WriteWiringCheck renders the wiring diff and reports whether it is clean, so
// the CLI can exit non-zero on drift. Reuses the same diff doctor reports.
func WriteWiringCheck(w io.Writer, hosts ...Host) bool {
	d := CheckWiring(hosts...)
	hostName := string(d.Host)
	if !d.SettingsFound {
		_, _ = fmt.Fprintln(w, Paint(hostName+" hook config not found at "+d.SettingsPath, DraculaRed))
		_, _ = fmt.Fprintf(w, "Nothing is wired. Run `ollie-hooks wiring %s` and add the entries.\n", hostName)
	}
	if d.Clean() {
		_, _ = fmt.Fprintf(w, "%s\n", Paint("wiring OK for "+hostName+": every supported event with rules is wired.", DraculaGreen))
		writeUnsupportedEvents(w, d.Unsupported)
		return true
	}
	if d.SettingsFound {
		_, _ = fmt.Fprintln(w, Paint("wiring drift: events with rules that are NOT wired:", DraculaRed))
	}
	for _, e := range d.Missing {
		_, _ = fmt.Fprintf(w, "  %s\n", Paint(string(e), DraculaOrange))
	}
	_, _ = fmt.Fprintf(w, "Fix: run `ollie-hooks wiring %s` and add the missing entries.\n", hostName)
	writeUnsupportedEvents(w, d.Unsupported)
	return false
}

func writeUnsupportedEvents(w io.Writer, events []EventName) {
	if len(events) == 0 {
		return
	}
	_, _ = fmt.Fprintln(w, "Unsupported by this host and intentionally skipped:")
	for _, event := range events {
		_, _ = fmt.Fprintf(w, "  %s\n", Paint(string(event), DraculaComment))
	}
}
