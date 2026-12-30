// Package syntax finds the parts of code that get a colour. The languages
// themselves come from MyGo's highlighter, which has no GUI code in it.
package syntax

import (
	"regexp"
	"slices"
	"strings"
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
	lang   *mygo.Language // nil if it isn't known
	groups []string       // the ones that are on
	// states[n] is what line n starts inside, such as a long comment. Only
	// the lines down to the lowest one asked for so far have one.
	states []state
}

type state struct {
	lexer   uint64
	heredoc string // the line that ends a shell's here-document, after "-" if it may have tabs
}

// Use picks the buffer to colour and the groups that are on for each
// language. Call it before anything else, and after each change.
func (h *Highlighter) Use(buf *buffer.Buffer, on map[string][]string) {
	lang := mygo.LanguageForText(buf.Path(), buf.Line(0))
	h.groups = nil
	if lang != nil {
		h.groups = on[lang.Name]
	}
	changed := buf.TakeChanged()
	if buf != h.buf || lang != h.lang {
		h.buf, h.lang, h.states = buf, lang, []state{{}}
	} else if changed+1 < len(h.states) {
		h.states = h.states[:changed+1] // the changed line still starts the same
	}
}

// LineComment is what starts a comment, or "" if that isn't known.
func (h *Highlighter) LineComment() string {
	if h.lang == nil {
		return ""
	}
	return h.lang.LineComment
}

// Line returns the spans of line n, or nil if the file isn't coloured.
func (h *Highlighter) Line(n int) []Span {
	if len(h.groups) == 0 {
		return nil
	}
	line, tokens := h.buf.Line(n), h.tokens(n)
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

// Code returns line n with a space for each character that is in a string or
// a comment.
func (h *Highlighter) Code(n int) string {
	line := h.buf.Line(n)
	if h.lang == nil {
		return line
	}
	var b strings.Builder
	at := 0
	for _, t := range h.tokens(n) {
		if text := line[at:t.End]; isCode(t.Kind) {
			b.WriteString(text)
		} else {
			b.WriteString(strings.Repeat(" ", utf8.RuneCountInString(text)))
		}
		at = t.End
	}
	return b.String()
}

func isCode(k mygo.TokenKind) bool { return groupOf[k] != "strings" && groupOf[k] != "comments" }

func (h *Highlighter) tokens(n int) []mygo.Token {
	var tokens []mygo.Token
	for i := len(h.states) - 1; i < n; i++ {
		var next state
		tokens, next = h.next(h.buf.Line(i), h.states[i], tokens[:0])
		h.states = append(h.states, next)
	}
	tokens, _ = h.next(h.buf.Line(n), h.states[n], tokens[:0])
	return tokens
}

// next splits one line into tokens, and returns what the line after it
// starts inside. MyGo doesn't know here-documents, so an apostrophe in one
// would turn the rest of the script into a string.
func (h *Highlighter) next(line string, s state, tokens []mygo.Token) ([]mygo.Token, state) {
	if s.heredoc != "" {
		end, tabs := strings.CutPrefix(s.heredoc, "-")
		if line == end || tabs && strings.TrimLeft(line, "\t") == end {
			s.heredoc = ""
		}
		if line != "" {
			tokens = append(tokens, mygo.Token{End: len(line), Kind: mygo.TokenString})
		}
		return tokens, s
	}
	tokens, s.lexer = h.lang.Tokenizer.Tokenize(line, s.lexer, tokens)
	if h.lang.Name == "Shell" {
		s.heredoc = heredoc(line, tokens)
	}
	return tokens, s
}

var heredocStart = regexp.MustCompile(`<<(-?)[ \t]*(?:'([^']+)'|"([^"]+)"|\\?([\w.]+))`)

// heredoc returns the end marker of a here-document that starts after line.
// shortcut: if a line starts several, only the first is known; keep a list
// if anyone writes scripts like that.
func heredoc(line string, tokens []mygo.Token) string {
	for _, m := range heredocStart.FindAllStringSubmatchIndex(line, -1) {
		before := line[:m[0]]
		if strings.HasSuffix(before, "<") || strings.Count(before, "((") > strings.Count(before, "))") {
			continue // <<< is a here-string, and in (( )) it shifts bits
		}
		i := slices.IndexFunc(tokens, func(t mygo.Token) bool { return t.End > m[0] })
		if !isCode(tokens[i].Kind) {
			continue
		}
		return string(heredocStart.ExpandString(nil, "$1$2$3$4", line, m))
	}
	return ""
}
