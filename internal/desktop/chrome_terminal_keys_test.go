package desktop

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The terminal's shortcuts: ⌘T makes and shows a tab, ⇧⌘[ / ⇧⌘] cycle its
// tabs, ⌥⌘W closes the active one, and ⌥⌘T only hides the panel.

func TestTerminalTabKeyOpensAndAddsTabs(t *testing.T) {
	h, _ := chromeRepo(t, 1280, 800)
	log := &terminalLog{}
	h.u.term.start = log.start

	h.key(ui.Cmd, ui.KeyT)
	if !h.u.term.open || len(h.u.term.tabs) != 1 || len(log.made) != 1 {
		t.Fatalf("⌘T: open %v tabs %d made %d", h.u.term.open, len(h.u.term.tabs), len(log.made))
	}
	h.key(ui.Cmd, ui.KeyT)
	if len(h.u.term.tabs) != 2 || h.u.term.active != 1 {
		t.Fatalf("second ⌘T: active %d of %d tabs", h.u.term.active, len(h.u.term.tabs))
	}
}

func TestTerminalTabKeysCycleAndWrap(t *testing.T) {
	h, _ := chromeRepo(t, 1280, 800)
	h.u.term.start = (&terminalLog{}).start
	for range 3 {
		h.key(ui.Cmd, ui.KeyT)
	}
	if h.u.term.active != 2 {
		t.Fatalf("active %d after three tabs", h.u.term.active)
	}
	h.key(ui.Cmd|ui.Shift, ui.KeyBracketRight)
	if h.u.term.active != 0 {
		t.Fatalf("⇧⌘] did not wrap to the first tab: active %d", h.u.term.active)
	}
	h.key(ui.Cmd|ui.Shift, ui.KeyBracketLeft)
	if h.u.term.active != 2 {
		t.Fatalf("⇧⌘[ did not wrap back to the last tab: active %d", h.u.term.active)
	}
}

func TestTerminalTabKeyClosesTheActiveTab(t *testing.T) {
	h, _ := chromeRepo(t, 1280, 800)
	log := &terminalLog{}
	h.u.term.start = log.start
	h.key(ui.Cmd, ui.KeyT)
	h.key(ui.Cmd, ui.KeyT)

	h.key(ui.Cmd|ui.Alt, ui.KeyW)
	if len(h.u.term.tabs) != 1 || h.u.term.active != 0 || !log.made[1].closed || log.made[0].closed {
		t.Fatalf("⌥⌘W: tabs %d active %d closed %v %v",
			len(h.u.term.tabs), h.u.term.active, log.made[0].closed, log.made[1].closed)
	}
	h.key(ui.Cmd|ui.Alt, ui.KeyW)
	if h.u.term.open || len(h.u.term.tabs) != 0 || !log.made[0].closed {
		t.Fatalf("closing the last tab left %+v", h.u.term)
	}
}

func TestTerminalToggleHidesWithoutEnding(t *testing.T) {
	h, _ := chromeRepo(t, 1280, 800)
	log := &terminalLog{}
	h.u.term.start = log.start

	h.key(ui.Cmd|ui.Alt, ui.KeyT)
	h.key(ui.Cmd|ui.Alt, ui.KeyT)
	if h.u.term.open || len(h.u.term.tabs) != 1 || log.made[0].closed {
		t.Fatalf("⌥⌘T ended the terminal: %+v", h.u.term)
	}
	h.key(ui.Cmd|ui.Alt, ui.KeyT)
	if !h.u.term.open || len(log.made) != 1 {
		t.Fatalf("reopening made %d terminals", len(log.made))
	}
}
