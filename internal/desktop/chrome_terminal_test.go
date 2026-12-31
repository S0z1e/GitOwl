package desktop

import (
	"errors"
	"path/filepath"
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
	if h.u.term.open || h.u.term.tabCount() != 0 {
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

func TestChromeTerminalKeepsTerminalsAcrossRepositorySwitch(t *testing.T) {
	h, dirA := chromeRepo(t, 1280, 800)
	log := &terminalLog{}
	h.u.term.start = log.start
	h.click("Terminal")

	// The panel stays open across the switch, shows the empty state of a
	// repository with no terminal, and does not start one on its own.
	other := h.Repo()
	h.open(other)
	h.tt.Frame()
	if !h.u.term.open || h.u.term.activeSession() != nil || len(log.made) != 1 {
		t.Fatalf("switching repository changed the terminals: open %v sessions %d", h.u.term.open, len(log.made))
	}
	if log.made[0].closed {
		t.Fatal("switching repository closed the terminal")
	}
	if !h.tt.HasText("No terminal in this worktree.") {
		t.Fatalf("missing the empty state in %q", h.tt.Texts())
	}

	// The Terminal button in a repository with no terminal makes one at its
	// root, instead of hiding the empty panel.
	h.u.lastActionAt = time.Time{}
	h.click("Terminal")
	if len(log.made) != 2 || log.made[1].dir != other || log.made[0].closed {
		t.Fatalf("new tab after switch: sessions %+v", log.made)
	}

	// Returning shows the first repository's terminal again, still running.
	h.open(dirA)
	h.tt.Frame()
	if !h.u.term.open || h.u.term.activeSession() != log.made[0] || log.made[0].closed || !h.tt.Focused("Fake terminal") {
		t.Fatalf("returning did not show the original terminal: open %v closed %v", h.u.term.open, log.made[0].closed)
	}
}

func TestChromeTerminalNoTerminalRepoStaysClosedOnSwitch(t *testing.T) {
	h, _ := chromeRepo(t, 1280, 800)
	log := &terminalLog{}
	h.u.term.start = log.start
	h.key(ui.Cmd|ui.Alt, ui.KeyT)
	h.key(ui.Cmd|ui.Alt, ui.KeyT) // hide the panel, keeping the terminal

	other := h.Repo()
	h.open(other)
	if h.u.term.open || len(log.made) != 1 || log.made[0].closed {
		t.Fatalf("switching with the panel hidden: open %v made %d closed %v", h.u.term.open, len(log.made), log.made[0].closed)
	}
	h.u.lastActionAt = time.Time{}
	h.key(ui.Cmd|ui.Alt, ui.KeyT)
	if !h.u.term.open || len(log.made) != 2 || log.made[1].dir != other {
		t.Fatalf("opening in the empty repository: open %v made %d", h.u.term.open, len(log.made))
	}
}

func TestChromeTerminalPerRepoMostRecentlyActive(t *testing.T) {
	h, dirA := chromeRepo(t, 1280, 800)
	log := &terminalLog{}
	h.u.term.start = log.start
	h.click("Terminal")
	h.click(h.u.t("terminalNew"))
	h.click(h.u.t("terminalNew"))
	h.click(h.u.t("terminalTab", "number", 1))
	h.click(h.u.t("terminalTab", "number", 2))

	// Leave and come back: the tab last chosen is the one shown.
	other := h.Repo()
	h.open(other)
	h.open(dirA)
	h.tt.Frame()
	if !h.u.term.open || h.u.term.activeIndex() != 1 || h.u.term.activeSession() != log.made[1] {
		t.Fatalf("returning to the repository: open %v active %d", h.u.term.open, h.u.term.activeIndex())
	}

	// Closing the active tab falls back to the most recently active of the
	// rest, which is tab 1, not the neighbouring tab 3.
	h.key(ui.Cmd|ui.Alt, ui.KeyW)
	if h.u.term.tabCount() != 2 || !log.made[1].closed || log.made[0].closed || log.made[2].closed {
		t.Fatalf("closing active tab: tabs %d closed %v %v %v", h.u.term.tabCount(), log.made[0].closed, log.made[1].closed, log.made[2].closed)
	}
	if h.u.term.activeSession() != log.made[0] || h.u.term.activeIndex() != 0 {
		t.Fatalf("fallback active %d, want the most recently active remaining tab", h.u.term.activeIndex())
	}
}

func TestChromeTerminalToggleShowsExistingWithoutNew(t *testing.T) {
	h, _ := chromeRepo(t, 1280, 800)
	log := &terminalLog{}
	h.u.term.start = log.start
	h.click("Terminal")
	h.click(h.u.t("terminalNew"))
	h.click(h.u.t("terminalTab", "number", 1))
	h.u.lastActionAt = time.Time{}
	h.key(ui.Cmd|ui.Alt, ui.KeyT)
	h.key(ui.Cmd|ui.Alt, ui.KeyT)
	if !h.u.term.open || len(log.made) != 2 || h.u.term.activeIndex() != 0 || h.u.term.activeSession() != log.made[0] {
		t.Fatalf("showing an existing repository's terminals: open %v made %d active %d", h.u.term.open, len(log.made), h.u.term.activeIndex())
	}
}

func TestChromeTerminalCloseRepositoryClosesOnlyItsTerminals(t *testing.T) {
	h, dirA := chromeRepo(t, 1280, 800)
	log := &terminalLog{}
	h.u.term.start = log.start
	h.click("Terminal")
	other := h.Repo()
	h.open(other)
	h.key(ui.Cmd, ui.KeyT)
	if len(log.made) != 2 || log.made[1].dir != other {
		t.Fatalf("second repository sessions: %+v", log.made)
	}

	h.u.CloseRepository()
	h.tt.Frame()
	if h.u.term.open || h.u.term.activeSession() != nil || !log.made[1].closed || log.made[0].closed {
		t.Fatalf("closing the repository: open %v closed %v %v", h.u.term.open, log.made[0].closed, log.made[1].closed)
	}

	// The other repository's terminal survived; reopening that repository
	// and showing the panel reuses it instead of starting another.
	h.open(dirA)
	if h.u.term.open {
		t.Fatal("opening a repository opened the panel on its own")
	}
	h.u.lastActionAt = time.Time{}
	h.click("Terminal")
	if !h.u.term.open || len(log.made) != 2 || h.u.term.activeSession() != log.made[0] || log.made[0].closed {
		t.Fatalf("reopening the repository: open %v made %d", h.u.term.open, len(log.made))
	}
}

func TestChromeTerminalSeparatesWorktreesOfOneRepository(t *testing.T) {
	h, main := chromeRepo(t, 1280, 800)
	log := &terminalLog{}
	h.u.term.start = log.start
	h.click("Terminal")

	base, _ := filepath.EvalSymlinks(t.TempDir())
	linked := filepath.Join(base, "linked")
	h.Git(main, "worktree", "add", "-q", "-b", "side", linked)
	h.open(linked)
	h.tt.Frame()
	if !h.u.term.open || h.u.term.activeSession() != nil || len(log.made) != 1 || log.made[0].closed {
		t.Fatalf("linked worktree: open %v sessions %d closed %v", h.u.term.open, len(log.made), log.made[0].closed)
	}
	h.u.lastActionAt = time.Time{}
	h.key(ui.Cmd, ui.KeyT)
	if len(log.made) != 2 || log.made[1].dir != linked || log.made[0].closed {
		t.Fatalf("new tab in linked worktree: sessions %+v", log.made)
	}

	h.open(main)
	h.tt.Frame()
	if h.u.term.activeSession() != log.made[0] || log.made[0].closed || log.made[1].closed {
		t.Fatalf("main worktree: closed %v %v", log.made[0].closed, log.made[1].closed)
	}
}

func TestChromeTerminalShutdownClosesEveryTerminal(t *testing.T) {
	h, _ := chromeRepo(t, 1280, 800)
	log := &terminalLog{}
	h.u.term.start = log.start
	h.click("Terminal")
	h.open(h.Repo())
	h.u.lastActionAt = time.Time{}
	h.key(ui.Cmd, ui.KeyT)
	if len(log.made) != 2 || log.made[0].closed || log.made[1].closed {
		t.Fatalf("before shutdown: sessions %+v", log.made)
	}

	h.u.Shutdown()
	h.tt.Frame()
	if !log.made[0].closed || !log.made[1].closed || h.u.term.open || h.u.term.activeSession() != nil || h.u.term.tabCount() != 0 {
		t.Fatalf("after shutdown: open %v sessions %d closed %v %v", h.u.term.open, h.u.term.tabCount(), log.made[0].closed, log.made[1].closed)
	}
}

func TestChromeTerminalRemoveWorktreeEndsItsTerminals(t *testing.T) {
	h, main := chromeRepo(t, 1280, 800)
	log := &terminalLog{}
	h.u.term.start = log.start
	h.click("Terminal") // main

	base, _ := filepath.EvalSymlinks(t.TempDir())
	linked := filepath.Join(base, "linked")
	h.Git(main, "worktree", "add", "-q", "-b", "side", linked)
	h.open(linked)
	h.u.lastActionAt = time.Time{}
	h.key(ui.Cmd, ui.KeyT) // linked
	if len(log.made) != 2 || log.made[1].dir != linked {
		t.Fatalf("linked worktree sessions: %+v", log.made)
	}

	h.open(main)
	found := false
	for _, w := range h.u.trees.list {
		if w.Path == linked {
			h.u.trees.removing = w
			found = true
		}
	}
	if !found {
		t.Fatalf("linked worktree not listed: %+v", h.u.trees.list)
	}
	h.u.removeWorktree()
	h.tt.Frame()
	if !log.made[1].closed || log.made[0].closed {
		t.Fatalf("after removing the worktree: closed main %v linked %v", log.made[0].closed, log.made[1].closed)
	}
	if h.u.term.groupFor(linked) != nil {
		t.Fatal("the removed worktree's terminal group is still there")
	}
	if !h.u.term.open || h.u.term.activeSession() != log.made[0] {
		t.Fatalf("main terminal after removing linked: open %v", h.u.term.open)
	}
}

func TestChromeTerminalCloseRepositoryEndsAllWorktreesOfTheRepository(t *testing.T) {
	h, main := chromeRepo(t, 1280, 800)
	log := &terminalLog{}
	h.u.term.start = log.start
	h.click("Terminal") // main

	base, _ := filepath.EvalSymlinks(t.TempDir())
	linked := filepath.Join(base, "linked")
	h.Git(main, "worktree", "add", "-q", "-b", "side", linked)
	h.open(linked)
	h.u.lastActionAt = time.Time{}
	h.click("Terminal") // linked
	if len(log.made) != 2 || log.made[1].dir != linked {
		t.Fatalf("linked worktree sessions: %+v", log.made)
	}

	other := h.Repo()
	h.open(other)
	h.u.lastActionAt = time.Time{}
	h.click("Terminal") // another repository
	if len(log.made) != 3 || log.made[2].dir != other {
		t.Fatalf("other repository sessions: %+v", log.made)
	}

	h.open(main)
	h.u.CloseRepository()
	h.tt.Frame()
	if !log.made[0].closed || !log.made[1].closed || log.made[2].closed || h.u.term.open || h.u.term.activeSession() != nil {
		t.Fatalf("closing the repository: open %v closed %v %v %v", h.u.term.open, log.made[0].closed, log.made[1].closed, log.made[2].closed)
	}
	if h.u.term.groupFor(main) != nil || h.u.term.groupFor(linked) != nil {
		t.Fatal("a worktree terminal group survived closing its repository")
	}

	// The other repository's terminal survived; reopening that repository
	// and showing the panel reuses it instead of starting another.
	h.open(other)
	if h.u.term.open {
		t.Fatal("opening a repository opened the panel on its own")
	}
	h.u.lastActionAt = time.Time{}
	h.click("Terminal")
	if !h.u.term.open || len(log.made) != 3 || h.u.term.activeSession() != log.made[2] || log.made[2].closed {
		t.Fatalf("reopening the other repository: open %v made %d", h.u.term.open, len(log.made))
	}
}

func TestChromeTerminalFocusOnContentMakesTabMostRecentlyActive(t *testing.T) {
	h, dirA := chromeRepo(t, 1280, 800)
	log := &terminalLog{}
	h.u.term.start = log.start
	h.click("Terminal")
	h.click(h.u.t("terminalNew"))
	h.click(h.u.t("terminalTab", "number", 1))
	h.tt.Frame()
	g := h.u.term.group()
	if g == nil || len(g.tabs) != 2 {
		t.Fatalf("sessions: %+v", log.made)
	}
	// Suppose tab 2 was more recent on paper; focusing the content of the
	// visible tab 1 must make tab 1 the last active one.
	g.tabs[1].lastUsed = h.u.term.stamp()
	before := g.tabs[0].lastUsed
	if err := h.tt.Click("Fake terminal"); err != nil {
		t.Fatalf("focus the terminal content: %v", err)
	}
	h.tt.Frame()
	if g.tabs[0].lastUsed <= before {
		t.Fatal("focus in the terminal content did not mark its tab active")
	}

	other := h.Repo()
	h.open(other)
	h.open(dirA)
	h.tt.Frame()
	if h.u.term.activeIndex() != 0 || h.u.term.activeSession() != log.made[0] {
		t.Fatalf("returning picked tab %d, want the tab focused in its content", h.u.term.activeIndex())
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
	if h.u.term.tabCount() != 5 {
		t.Fatalf("tabs %d after five presses of the new-tab button", h.u.term.tabCount())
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
	if h.u.term.tabCount() != 4 || !log.made[4].closed {
		t.Fatalf("tabs %d closed %v", h.u.term.tabCount(), log.made[4].closed)
	}

	// So is the one a shortcut chooses.
	h.key(ui.Cmd|ui.Shift, ui.KeyBracketLeft)
	h.click(h.u.t("terminalTabClose", "number", 3))
	if h.u.term.tabCount() != 3 || !log.made[2].closed {
		t.Fatalf("tabs %d closed %v after cycling left", h.u.term.tabCount(), log.made[2].closed)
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
	if h.u.term.tabCount() != 3 || h.u.term.activeIndex() != 2 {
		t.Fatalf("tabs %d active %d", h.u.term.tabCount(), h.u.term.activeIndex())
	}
	if len(log.made) != 3 || log.made[2].dir != dir {
		t.Fatalf("sessions %+v, want three in %q", log.made, dir)
	}
	if !h.tt.Focused("Fake terminal") {
		t.Fatal("the new tab is not focused")
	}
	// Clicking a tab shows it and takes the focus.
	h.click(h.u.t("terminalTab", "number", 1))
	if h.u.term.activeIndex() != 0 || !h.tt.Focused("Fake terminal") {
		t.Fatalf("active %d after clicking the first tab", h.u.term.activeIndex())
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
	if !h.u.term.open || h.u.term.tabCount() != 1 || h.u.term.activeIndex() != 0 {
		t.Fatalf("after closing the first tab: %+v", h.u.term)
	}
	if !log.made[0].closed || log.made[1].closed {
		t.Fatalf("closed %v %v", log.made[0].closed, log.made[1].closed)
	}
	// The last one: closing it closes the panel too.
	h.click(h.u.t("terminalTabClose", "number", 1))
	if h.u.term.open || h.u.term.tabCount() != 0 || !log.made[1].closed {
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
	if h.u.term.open || h.u.term.tabCount() != 2 || log.made[0].closed || log.made[1].closed {
		t.Fatalf("toggle closed the terminals: %+v", h.u.term)
	}
	h.key(ui.Cmd|ui.Alt, ui.KeyT)
	if !h.u.term.open || len(log.made) != 2 || h.u.term.activeIndex() != 1 {
		t.Fatalf("reopening made %d sessions, active %d", len(log.made), h.u.term.activeIndex())
	}
	if !h.tt.Focused("Fake terminal") {
		t.Fatal("the reopened tab is not focused")
	}
	// The header's hide button hides without ending the tabs either.
	h.click(h.u.t("terminalHide"))
	if h.u.term.open || h.u.term.tabCount() != 2 || log.made[0].closed || log.made[1].closed {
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
	if !h.u.term.open || h.u.term.tabCount() != 1 {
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
