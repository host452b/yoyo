package agent

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/host452b/yoyo/internal/screen"
)

// Composer describes one visible, single-line chat input. A busy composer
// can accept a queue request but cannot receive an automatic submission.
type Composer struct {
	Text    string
	Busy    bool
	End     bool
	Context string
}

func (k Kind) Composer(v screen.Snapshot) (Composer, bool) {
	var c Composer
	if !v.CursorVisible || (k != KindCodex && k != KindClaude) {
		return c, false
	}
	marker := "› "
	if k == KindClaude {
		marker = "❯ "
	}
	lines := strings.Split(v.Text, "\n")
	row := v.CursorY
	if row < 0 || row >= len(lines) {
		return c, false
	}
	raw := strings.TrimLeft(lines[row], " ")
	if !strings.HasPrefix(raw, marker) {
		return c, false
	}
	indent := len(lines[row]) - len(raw)
	c.Text = strings.TrimRight(strings.TrimPrefix(raw, marker), " ")
	if k == KindCodex && v.CursorX == indent+2 && c.Text == "Ask Codex to do anything" {
		c.Text = ""
	}
	if strings.IndexFunc(c.Text, unicode.IsControl) >= 0 || strings.HasPrefix(strings.TrimSpace(c.Text), "[Pasted ") {
		return c, false
	}
	c.Context = strings.TrimSpace(strings.Join(lines[:row], "\n"))
	lower := strings.ToLower(c.Context)
	c.Busy = strings.Contains(lower, "esc to interrupt") || strings.Contains(lower, "esc to stop") || strings.Contains(lower, "queued messages")
	footer := false
	metadata := false
	for _, line := range lines[row+1:] {
		l := strings.TrimSpace(line)
		if afkSeparator(l) {
			continue
		}
		switch {
		case idleShortcuts.MatchString(l):
			footer = true
		case k == KindCodex && (l == "tab to queue message" || strings.HasPrefix(l, "← for agents · ? for shortcuts")):
			footer = true
		case l == "esc to interrupt" || l == "esc to stop":
			c.Busy = true
			footer = true
		case k == KindCodex && !footer && strings.Contains(l, "·") && (strings.Contains(l, "Context ") || strings.Contains(l, " in · ")):
			metadata = true
		case metadata && !footer && !strings.Contains(strings.ToLower(l), "enter") && !strings.Contains(l, "›") && !strings.Contains(l, "esc to"):
		// A long model and working directory line can wrap.
		default:
			return c, false
		}
	}
	if !footer {
		return c, false
	}
	// vt10x stores a cell per rune. Some clients position the cursor using
	// terminal display columns instead. Accept either for East Asian text.
	width := 0
	for _, r := range c.Text {
		width++
		if unicode.In(r, unicode.Han, unicode.Hangul, unicode.Hiragana, unicode.Katakana) || r >= 0xff01 && r <= 0xff60 {
			width++
		}
	}
	x := v.CursorX - indent - 2
	c.End = x == utf8.RuneCountInString(c.Text) || x == width
	return c, true
}
