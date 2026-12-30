// Package syntax finds the parts of code that get a colour. The languages
// themselves come from MyGo's highlighter, which has no GUI code in it.
package syntax

import (
	"slices"
	"unicode/utf8"

	mygo "github.com/egoist/mygo/ui/syntax"

	"github.com/Hi-kue/nordo/internal/buffer"
)

// Groups are the kinds of code that a config can turn on.
var Groups = []string{"keywords", "types", "functions", "constants", "numbers", "strings", "comments"}

// groupOf leaves out variables and punctuation, which look like plain text.
var groupOf = map[mygo.TokenKind]string{
	mygo.TokenKeyword:   "keywords",
	mygo.TokenMeta:      "keywords", // #include, @import, decorators
	mygo.TokenTag:       "keywords",
	mygo.TokenHeading:   "keywords",
	mygo.TokenType:      "types",
	mygo.TokenAttribute: "types",
	mygo.TokenFunction:  "functions",
	mygo.TokenConstant:  "constants",
	mygo.TokenNumber:    "numbers",
	mygo.TokenString:    "strings",
	mygo.TokenEscape:    "strings",
	mygo.TokenRegexp:    "strings",
	mygo.TokenCode:      "strings",
	mygo.TokenComment:   "comments",
}

// Language returns the full name of a language, such as "Shell" for "bash".
func Language(name string) (string, bool) {
	if l := mygo.LanguageNamed(name); l != nil {
		return l.Name, true
	}
	return "", false
}

// Span is a run of text from the end of the span before it to the rune
// column End. Group is empty if it has no colour.
type Span struct {
	End   int
	Group string
}

// Highlighter colours one buffer at a time.
type Highlighter struct {
	buf    *buffer.Buffer
	lang   *mygo.Language // nil if the file isn't coloured
	groups []string
	// states[n] is what line n starts inside, such as a long comment. Only
	// the lines down to the lowest one shown so far have one.
	states []uint64
}

// Use picks the buffer to colour and the groups that are on for each
// language. Call it before each draw.
func (h *Highlighter) Use(buf *buffer.Buffer, on map[string][]string) {
	var lang *mygo.Language
	if len(on) > 0 {
		lang = mygo.LanguageForText(buf.Path(), buf.Line(0))
	}
	if lang != nil {
		h.groups = on[lang.Name]
		if len(h.groups) == 0 {
			lang = nil
		}
	}
	changed := buf.TakeChanged()
	if buf != h.buf || lang != h.lang {
		h.buf, h.lang, h.states = buf, lang, nil
	} else if changed+1 < len(h.states) {
		h.states = h.states[:changed+1] // the changed line still starts the same
	}
}

// Line returns the spans of line n, or nil if the file isn't coloured.
func (h *Highlighter) Line(n int) []Span {
	if h.lang == nil {
		return nil
	}
	if len(h.states) == 0 {
		h.states = append(h.states, 0)
	}
	var tokens []mygo.Token
	for i := len(h.states) - 1; i < n; i++ {
		var next uint64
		tokens, next = h.lang.Tokenizer.Tokenize(h.buf.Line(i), h.states[i], tokens[:0])
		h.states = append(h.states, next)
	}
	line := h.buf.Line(n)
	tokens, _ = h.lang.Tokenizer.Tokenize(line, h.states[n], tokens[:0])
	spans := make([]Span, 0, len(tokens))
	at, col := 0, 0
	for _, t := range tokens {
		col += utf8.RuneCountInString(line[at:t.End])
		at = t.End
		group := groupOf[t.Kind]
		if !slices.Contains(h.groups, group) {
			group = ""
		}
		spans = append(spans, Span{col, group})
	}
	return spans
}
