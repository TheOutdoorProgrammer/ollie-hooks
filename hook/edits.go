package hook

import (
	"encoding/json"
	"path/filepath"
	"strings"
)

// TextEdit is one before/after pair from a file-editing tool. A Write has no
// before, so Before is empty and After is the whole file.
type TextEdit struct {
	Before string
	After  string
}

// EditedFile is what a Write, Edit or MultiEdit did to one file. Scoping a
// PostToolUse rule to what a change introduced, rather than the whole file, is
// what keeps it from screaming about pre-existing code on every edit.
type EditedFile struct {
	Path  string
	Edits []TextEdit
}

// Added is the introduced text alone, for rules with no use for the old.
func (f EditedFile) Added() []string {
	out := make([]string, 0, len(f.Edits))
	for _, e := range f.Edits {
		out = append(out, e.After)
	}
	return out
}

// Ext is the file's lowercased extension, including the dot. Lowercased
// because a rule keyed on ".md" must still fire on README.MD.
func (f EditedFile) Ext() string {
	return strings.ToLower(filepath.Ext(f.Path))
}

// EditedFile decodes a file-editing tool call. ok is false for any other tool,
// or when the input carries no readable path — a shape we cannot read is not
// something to guess at.
func (e *Event) EditedFile() (EditedFile, bool) {
	files := e.EditedFiles()
	if len(files) == 0 {
		return EditedFile{}, false
	}
	return files[0], true
}

// EditedFiles decodes every file touched by one editing call.
// Claude editing tools carry one structured edit while Codex apply_patch can
// carry several file sections in one command.
func (e *Event) EditedFiles() []EditedFile {
	if e.ToolName == "apply_patch" {
		var in struct {
			Command string `json:"command"`
		}
		if json.Unmarshal(e.ToolInput, &in) != nil {
			return nil
		}
		return parseApplyPatch(in.Command, e.CWD)
	}

	var in struct {
		FilePath string `json:"file_path"`
		// NotebookEdit carries its path under a different key, and a rule that
		// only reads file_path lets every notebook edit through unexamined.
		NotebookPath string `json:"notebook_path"`
		Content      string `json:"content"`
		OldString    string `json:"old_string"`
		NewString    string `json:"new_string"`
		NewSource    string `json:"new_source"`
		OldSource    string `json:"old_source"`
		Edits        []struct {
			OldString string `json:"old_string"`
			NewString string `json:"new_string"`
		} `json:"edits"`
	}
	if err := json.Unmarshal(e.ToolInput, &in); err != nil {
		return nil
	}
	path := in.FilePath
	if path == "" {
		path = in.NotebookPath
	}
	if path == "" {
		return nil
	}

	f := EditedFile{Path: absolutise(path, e.CWD)}
	switch e.ToolName {
	case "Write":
		f.Edits = []TextEdit{{After: in.Content}}
	case "Edit":
		f.Edits = []TextEdit{{Before: in.OldString, After: in.NewString}}
	case "NotebookEdit":
		f.Edits = []TextEdit{{Before: in.OldSource, After: in.NewSource}}
	case "MultiEdit":
		for _, ed := range in.Edits {
			f.Edits = append(f.Edits, TextEdit{Before: ed.OldString, After: ed.NewString})
		}
	default:
		return nil
	}
	return []EditedFile{f}
}

type patchFile struct {
	file   EditedFile
	before []string
	after  []string
	mode   string
}

// parseApplyPatch reads the file headers and changed lines from Codex's patch
// grammar. Context is deliberately excluded so touched-line checks do not
// report pre-existing prose or comments.
func parseApplyPatch(command, cwd string) []EditedFile {
	command = strings.ReplaceAll(command, "\r\n", "\n")
	var files []EditedFile
	var current *patchFile

	flushEdit := func() {
		if current == nil || len(current.before)+len(current.after) == 0 {
			return
		}
		current.file.Edits = append(current.file.Edits, TextEdit{
			Before: strings.Join(current.before, "\n"),
			After:  strings.Join(current.after, "\n"),
		})
		current.before = nil
		current.after = nil
	}
	flushFile := func() {
		if current == nil {
			return
		}
		flushEdit()
		files = append(files, current.file)
		current = nil
	}
	startFile := func(path, mode string) {
		flushFile()
		path = strings.TrimSpace(path)
		if path == "" {
			return
		}
		current = &patchFile{
			file: EditedFile{Path: absolutise(path, cwd)},
			mode: mode,
		}
	}

	for _, line := range strings.Split(command, "\n") {
		switch {
		case strings.HasPrefix(line, "*** Add File: "):
			startFile(strings.TrimPrefix(line, "*** Add File: "), "add")
		case strings.HasPrefix(line, "*** Update File: "):
			startFile(strings.TrimPrefix(line, "*** Update File: "), "update")
		case strings.HasPrefix(line, "*** Delete File: "):
			startFile(strings.TrimPrefix(line, "*** Delete File: "), "delete")
		case strings.HasPrefix(line, "*** Move to: ") && current != nil:
			source := current.file.Path
			current.file.Path = absolutise(strings.TrimSpace(strings.TrimPrefix(line, "*** Move to: ")), cwd)
			files = append(files, EditedFile{Path: source})
		case strings.HasPrefix(line, "@@") && current != nil:
			flushEdit()
		case line == "*** End Patch":
			flushFile()
		case current == nil:
			continue
		case current.mode == "add" && strings.HasPrefix(line, "+"):
			current.after = append(current.after, strings.TrimPrefix(line, "+"))
		case current.mode == "update" && strings.HasPrefix(line, "+"):
			current.after = append(current.after, strings.TrimPrefix(line, "+"))
		case current.mode == "update" && strings.HasPrefix(line, "-"):
			current.before = append(current.before, strings.TrimPrefix(line, "-"))
		}
	}
	flushFile()
	return files
}

// absolutise resolves a relative tool path against the event's working
// directory, so a path-matching rule sees the same string however the tool
// call happened to be phrased.
func absolutise(path, cwd string) string {
	if cwd == "" || filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(cwd, path)
}
