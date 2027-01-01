package editor

import (
	"cmp"
	"slices"
	"strings"
)

// Hint is one line of help: "CTRL+Q: Closes the nordo editor."
type Hint struct{ Label, Does string }

func (h Hint) String() string { return h.Label + ": " + h.Does }

var Descriptions = map[string]string{
	"save":              "Saves the file.",
	"save_all":          "Saves the file.",
	"save_force":        "Saves over outside changes.",
	"quit":              "Closes the nordo editor.",
	"quit_force":        "Closes without saving.",
	"open":              "Opens another file.",
	"new_file":          "Starts a new file.",
	"open_project":      "Works in another folder.",
	"open_config":       "Opens your config.",
	"pick_theme":        "Changes the theme.",
	"command_bar":       "Opens the command bar.",
	"show_keys":         "Shows or hides this list.",
	"undo":              "Undoes the last change.",
	"redo":              "Redoes what you undid.",
	"copy":              "Copies the selection or line.",
	"cut":               "Cuts the selection or line.",
	"paste":             "Pastes what you copied.",
	"select_all":        "Selects everything.",
	"duplicate_line":    "Duplicates the line.",
	"cut_line":          "Cuts the line.",
	"newline":           "Starts a new line.",
	"tab":               "Indents the line or selection.",
	"unindent":          "Moves lines back one indent.",
	"goto_line":         "Goes to a line number.",
	"toggle_wrap":       "Wraps long lines, or stops.",
	"goto_bracket":      "Goes to the matching bracket.",
	"toggle_comment":    "Comments lines out, or back in.",
	"word_left":         "Moves one word left.",
	"word_right":        "Moves one word right.",
	"select_word_left":  "Selects one word left.",
	"select_word_right": "Selects one word right.",
	"delete_word_left":  "Deletes one word left.",
	"delete_word_right": "Deletes one word right.",
	"backspace":         "Deletes to the left.",
	"delete":            "Deletes to the right.",
	"find":              "Finds text.",
	"find_next":         "Goes to the next match.",
	"replace":           "Finds and replaces text.",
	"cursor_left":       "Moves one character left.",
	"cursor_right":      "Moves one character right.",
	"cursor_up":         "Moves up one line.",
	"cursor_down":       "Moves down one line.",
	"page_up":           "Moves up one page.",
	"page_down":         "Moves down one page.",
	"line_start":        "Goes to the line's start.",
	"line_end":          "Goes to the line's end.",
	"file_start":        "Goes to the file's start.",
	"file_end":          "Goes to the file's end.",
	"select_left":       "Selects one character left.",
	"select_right":      "Selects one character right.",
	"select_up":         "Selects up one line.",
	"select_down":       "Selects down one line.",
	"select_line_start": "Selects to the line's start.",
	"select_line_end":   "Selects to the line's end.",
}

// Hints lists everything the user can run, the most useful first: shortcuts,
// then macros and commands without a key, by the name to type in the command
// bar, then plain keys such as arrows.
func (e *Editor) Hints() []Hint {
	type entry struct {
		Hint
		rank int
	}
	var entries []entry
	add := func(rank int, label, does string) {
		entries = append(entries, entry{Hint{label, does}, rank})
	}
	bound := map[string]bool{}
	for key, b := range e.Keys.Bindings {
		rank := 4
		switch {
		case strings.HasPrefix(key, "ctrl-"):
			rank = 0
		case strings.HasPrefix(key, "alt-"):
			rank = 1
		case strings.HasPrefix(key, "shift-"):
			rank = 3
		}
		bound[b.Command] = true
		h := e.HintFor(key)
		add(rank, h.Label, h.Does)
	}
	for name := range e.macros {
		if !bound[name] {
			add(2, name, e.describe(name))
		}
	}
	for name := range e.commands {
		if !bound[name] {
			add(2, name, e.describe(name))
		}
	}
	slices.SortFunc(entries, func(a, b entry) int {
		return cmp.Or(a.rank-b.rank, cmp.Compare(a.Label, b.Label))
	})
	hints := make([]Hint, len(entries))
	for i, entry := range entries {
		hints[i] = entry.Hint
	}
	return hints
}

func (e *Editor) describe(name string) string {
	if e.IsMacro(name) {
		return "Runs your " + name + " macro."
	}
	return cmp.Or(Descriptions[name], "Runs "+name+".")
}

// HintFor describes one key.
func (e *Editor) HintFor(key string) Hint {
	b, ok := e.Keys.Lookup(key)
	switch {
	case !ok:
		return Hint{keyLabel(key), "Not set."}
	case b.Fn != nil:
		return Hint{keyLabel(key), "Runs a function from your config."}
	}
	return Hint{keyLabel(key), e.describe(b.Command)}
}

// keyLabel writes "ctrl-q" as "CTRL+Q".
func keyLabel(key string) string {
	label := ""
	for _, m := range modifiers {
		if rest, ok := strings.CutPrefix(key, m+"-"); ok {
			label, key = label+strings.ToUpper(m)+"+", rest
		}
	}
	return label + strings.ToUpper(key)
}
