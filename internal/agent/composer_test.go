package agent

import (
	"testing"

	"github.com/host452b/yoyo/internal/screen"
)

func TestComposer(t *testing.T) {
	for _, tc := range []struct {
		kind         Kind
		line, footer string
		x            int
		text         string
		ok, busy     bool
	}{
		{KindCodex, "› Ask Codex to do anything", "GPT · 0 in · 0 out · Context 100% left\n~/work\n← for agents · ? for shortcuts  ⚠ 2 warnings", 2, "", true, false},
		{KindCodex, "› 测试", "GPT · 0 in · 0 out · Context 100% left\n~/work\ntab to queue message", 6, "测试", true, false},
		{KindClaude, "❯ test", "? for shortcuts", 6, "test", true, false},
		{KindCodex, "› B", "esc to interrupt", 3, "B", true, true},
		{KindClaude, "❯ 1. Yes", "Esc to cancel", 7, "", false, false},
		{KindCodex, "› B", "multiline\n? for shortcuts", 3, "", false, false},
		{KindCodex, "› [Pasted text #1]", "? for shortcuts", 18, "", false, false},
		{KindUnknown, "› B", "? for shortcuts", 3, "", false, false},
	} {
		v := screen.Snapshot{Text: "\n" + tc.line + "\n" + tc.footer, CursorY: 1, CursorX: tc.x, CursorVisible: true}
		c, ok := tc.kind.Composer(v)
		if ok != tc.ok || ok && (!c.End || c.Text != tc.text || c.Busy != tc.busy) {
			t.Errorf("%s: %+v %v", tc.line, c, ok)
		}
	}
}
