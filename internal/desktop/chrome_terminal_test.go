package desktop

import (
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// fakeTerminal is a terminalSession that records its life, so tests run
// without starting a shell.
type fakeTerminal struct {
	dir    string
	closed bool
}

func (f *fakeTerminal) View(c *ui.Context) ui.Element {
	return ui.Box(c).Focusable().Label("Fake terminal")
}

func (f *fakeTerminal) Close() error {
	f.closed = true
	return nil
}

// terminalLog records the sessions the panel starts.
type terminalLog struct{ made []*fakeTerminal }

func (l *terminalLog) start(dir string) (terminalSession, error) {
	f := &fakeTerminal{dir: dir}
	l.made = append(l.made, f)
	return f, nil
}

func TestChromeTerminalTogglesAndReleases(t *testing.T) {
	h, dir := chromeRepo(t, 1280, 800)
	log := &terminalLog{}
	h.u.term.start = log.start

	h.click("Terminal")
	if !h.u.term.open || h.u.term.activeSession() == nil {
		t.Fatalf("Terminal did not open the panel: %+v", h.u.term)
	}
	if len(log.made) != 1 || log.made[0].dir != dir {
		t.Fatalf("sessions %+v, want one in %q", log.made, dir)
	}
	if !h.tt.Focused("Fake terminal") {
		t.Fatalf("terminal not focused in %q", h.tt.Texts())
	}

	h.click(h.u.t("terminalTabClose", "number", 1))
	if h.u.term.open || len(h.u.term.tabs) != 0 {
		t.Fatalf("close left the panel %+v", h.u.term)
	}
	if !log.made[0].closed {
		t.Fatal("close did not end the terminal")
	}

	// The next open starts a new terminal.
	h.u.lastActionAt = time.Time{}
	h.key(ui.Cmd|ui.Alt, ui.KeyT)
	if !h.u.term.open || len(log.made) != 2 {
		t.Fatalf("reopen made %d sessions, open %v", len(log.made), h.u.term.open)
	}
	if log.made[1] == log.made[0] || log.made[1].dir != dir {
		t.Fatalf("reopen reused %+v", log.made[1])
	}
}

func TestChromeTerminalShortcutToggles(t *testing.T) {
	h, _ := chromeRepo(t, 1280, 800)
	log := &terminalLog{}
	h.u.term.start = log.start

	h.key(ui.Cmd|ui.Alt, ui.KeyT)
	if !h.u.term.open {
		t.Fatal("⌥⌘T did not open the panel")
	}
	h.key(ui.Cmd|ui.Alt, ui.KeyT)
	if h.u.term.open || h.u.term.activeSession() == nil || log.made[0].closed {
		t.Fatalf("⌥⌘T did not hide the panel and keep the terminal: %+v", h.u.term)
	}
	if len(log.made) != 1 {
		t.Fatalf("hiding made %d sessions", len(log.made))
	}
}

func TestChromeTerminalNeedsARepository(t *testing.T) {
	h, _ := chromeHarness(t, 1280, 800)
	log := &terminalLog{}
	h.u.term.start = log.start

	h.u.Do(ActionTerminal)
	h.tt.Frame()
	if h.u.term.open || len(log.made) != 0 {
		t.Fatalf("terminal opened without a repository: %+v", h.u.term)
	}
}

func TestChromeTerminalClosesOnRepositoryChange(t *testing.T) {
	h, _ := chromeRepo(t, 1280, 800)
	log := &terminalLog{}
	h.u.term.start = log.start
	h.click("Terminal")

	other := h.Repo()
	h.open(other)
	if h.u.term.open || h.u.term.activeSession() != nil || !log.made[0].closed {
		t.Fatalf("switching repository left the terminal %+v", h.u.term)
	}

	// Closing the repository resets it too.
	h.click("Terminal")
	last := log.made[len(log.made)-1]
	h.u.CloseRepository()
	h.tt.Frame()
	if h.u.term.open || h.u.term.activeSession() != nil || !last.closed {
		t.Fatalf("closing the repository left the terminal %+v", h.u.term)
	}
}

func TestChromeTerminalInNarrowWindow(t *testing.T) {
	h, _ := chromeRepo(t, 700, 800)
	h.u.term.start = (&terminalLog{}).start

	h.click("Terminal")
	h.want("Fake terminal", h.u.t("terminalHide"))
	if !h.u.term.open {
		t.Fatal("the narrow window did not open the panel")
	}
}

func TestChromeTerminalNewButtonStaysReachable(t *testing.T) {
	h, _ := chromeRepo(t, 700, 800)
	log := &terminalLog{}
	h.u.term.start = log.start
	h.click("Terminal")

	// The tabs overflow the narrow header; the new-tab button must not.
	for range 4 {
		h.click(h.u.t("terminalNew"))
	}
	if len(h.u.term.tabs) != 5 {
		t.Fatalf("tabs %d after five presses of the new-tab button", len(h.u.term.tabs))
	}
}

func TestChromeTerminalKeepsTheChosenTabInView(t *testing.T) {
	h, _ := chromeRepo(t, 700, 800)
	log := &terminalLog{}
	h.u.term.start = log.start
	h.click("Terminal")
	for range 4 {
		h.click(h.u.t("terminalNew"))
	}

	// The strip is narrower than its tabs: the one just opened is scrolled
	// into view, so its close button is there to press.
	h.click(h.u.t("terminalTabClose", "number", 5))
	if len(h.u.term.tabs) != 4 || !log.made[4].closed {
		t.Fatalf("tabs %d closed %v", len(h.u.term.tabs), log.made[4].closed)
	}

	// So is the one a shortcut chooses.
	h.key(ui.Cmd|ui.Shift, ui.KeyBracketLeft)
	h.click(h.u.t("terminalTabClose", "number", 3))
	if len(h.u.term.tabs) != 3 || !log.made[2].closed {
		t.Fatalf("tabs %d closed %v after cycling left", len(h.u.term.tabs), log.made[2].closed)
	}
}

func TestChromeTerminalStartFailure(t *testing.T) {
	h, _ := chromeRepo(t, 1280, 800)
	h.u.term.start = func(string) (terminalSession, error) { return nil, errors.New("no library") }

	h.u.Do(ActionTerminal)
	h.tt.Frame()
	if h.u.term.open || h.u.term.activeSession() != nil {
		t.Fatalf("a failed start left the panel open: %+v", h.u.term)
	}
	h.want("The terminal could not start.", "no library")
}

func TestChromeTerminalOpensTabs(t *testing.T) {
	h, dir := chromeRepo(t, 1280, 800)
	log := &terminalLog{}
	h.u.term.start = log.start

	h.click("Terminal")
	h.click(h.u.t("terminalNew"))
	h.click(h.u.t("terminalNew"))
	if len(h.u.term.tabs) != 3 || h.u.term.active != 2 {
		t.Fatalf("tabs %d active %d", len(h.u.term.tabs), h.u.term.active)
	}
	if len(log.made) != 3 || log.made[2].dir != dir {
		t.Fatalf("sessions %+v, want three in %q", log.made, dir)
	}
	if !h.tt.Focused("Fake terminal") {
		t.Fatal("the new tab is not focused")
	}
	// Clicking a tab shows it and takes the focus.
	h.click(h.u.t("terminalTab", "number", 1))
	if h.u.term.active != 0 || !h.tt.Focused("Fake terminal") {
		t.Fatalf("active %d after clicking the first tab", h.u.term.active)
	}
}

func TestChromeTerminalFocusFollowsTheTab(t *testing.T) {
	h, _ := chromeRepo(t, 1280, 800)
	log := &terminalLog{}
	h.u.term.start = log.start
	h.click("Terminal")

	// The summary field has the keyboard when the panel is already open.
	h.click("Summary")
	h.click(h.u.t("terminalNew"))
	if !h.tt.Focused("Fake terminal") {
		t.Fatal("a new tab did not take the keyboard focus")
	}

	h.click("Summary")
	h.click(h.u.t("terminalTab", "number", 1))
	if !h.tt.Focused("Fake terminal") {
		t.Fatal("switching tabs did not take the keyboard focus")
	}
}

func TestChromeTerminalClosesOneTabAtATime(t *testing.T) {
	h, _ := chromeRepo(t, 1280, 800)
	log := &terminalLog{}
	h.u.term.start = log.start
	h.click("Terminal")
	h.click(h.u.t("terminalNew"))

	// The first tab's × closes that tab, not the active second one.
	h.click(h.u.t("terminalTabClose", "number", 1))
	if !h.u.term.open || len(h.u.term.tabs) != 1 || h.u.term.active != 0 {
		t.Fatalf("after closing the first tab: %+v", h.u.term)
	}
	if !log.made[0].closed || log.made[1].closed {
		t.Fatalf("closed %v %v", log.made[0].closed, log.made[1].closed)
	}
	// The last one: closing it closes the panel too.
	h.click(h.u.t("terminalTabClose", "number", 1))
	if h.u.term.open || len(h.u.term.tabs) != 0 || !log.made[1].closed {
		t.Fatalf("after closing the last tab: %+v", h.u.term)
	}
}

func TestChromeTerminalToggleHidesAndKeepsTabs(t *testing.T) {
	h, _ := chromeRepo(t, 1280, 800)
	log := &terminalLog{}
	h.u.term.start = log.start
	h.key(ui.Cmd|ui.Alt, ui.KeyT)
	h.click(h.u.t("terminalNew"))
	h.key(ui.Cmd|ui.Alt, ui.KeyT)
	if h.u.term.open || len(h.u.term.tabs) != 2 || log.made[0].closed || log.made[1].closed {
		t.Fatalf("toggle closed the terminals: %+v", h.u.term)
	}
	h.key(ui.Cmd|ui.Alt, ui.KeyT)
	if !h.u.term.open || len(log.made) != 2 || h.u.term.active != 1 {
		t.Fatalf("reopening made %d sessions, active %d", len(log.made), h.u.term.active)
	}
	if !h.tt.Focused("Fake terminal") {
		t.Fatal("the reopened tab is not focused")
	}
	// The header's hide button hides without ending the tabs either.
	h.click(h.u.t("terminalHide"))
	if h.u.term.open || len(h.u.term.tabs) != 2 || log.made[0].closed || log.made[1].closed {
		t.Fatalf("hiding from the header closed the terminals: %+v", h.u.term)
	}
}

func TestChromeTerminalNewTabFailureKeepsThePanel(t *testing.T) {
	h, _ := chromeRepo(t, 1280, 800)
	h.u.term.start = (&terminalLog{}).start
	h.click("Terminal")
	h.u.term.start = func(string) (terminalSession, error) { return nil, errors.New("no pty") }

	h.click(h.u.t("terminalNew"))
	h.tt.Frame()
	if !h.u.term.open || len(h.u.term.tabs) != 1 {
		t.Fatalf("a failed tab changed the panel: %+v", h.u.term)
	}
	h.want("The terminal could not start.", "no pty")
}

func TestChromeTerminalGripResizes(t *testing.T) {
	const height = 800
	h, _ := chromeRepo(t, 1280, height)
	h.u.term.start = (&terminalLog{}).start
	h.click("Terminal")

	grip := func() float32 { return height - h.u.term.panelHeight() + terminalGripHeight/2 }
	const x = 700 // right of the navigation column, over the panel
	h.tt.Press(x, grip())
	h.tt.Move(x, grip()-100)
	h.tt.Frame()
	h.tt.Release(x, grip())
	if got := h.u.term.panelHeight(); got != terminalPanelHeight+100 {
		t.Fatalf("height %v after dragging up 100", got)
	}

	// Dragging far down stops at the minimum.
	h.tt.Press(x, grip())
	h.tt.Move(x, height-10)
	h.tt.Frame()
	h.tt.Release(x, height-10)
	if got := h.u.term.panelHeight(); got != terminalPanelMinHeight {
		t.Fatalf("height %v after dragging far down", got)
	}

	// Dragging far up stops at the maximum.
	h.tt.Press(x, grip())
	h.tt.Move(x, 10)
	h.tt.Frame()
	h.tt.Release(x, 10)
	if got := h.u.term.panelHeight(); got != terminalPanelMaxHeight {
		t.Fatalf("height %v after dragging far up", got)
	}
}
