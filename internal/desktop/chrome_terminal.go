package desktop

import (
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"

	"gitowl/internal/desktop/designicons"
)

// The embedded terminal's sizes, in DIPs.
const (
	// terminalPanelHeight is the panel's height until its grip moves it.
	terminalPanelHeight = 190
	// terminalPanelMinHeight and terminalPanelMaxHeight bound the panel
	// as its grip drags it taller or shorter.
	terminalPanelMinHeight = 120
	terminalPanelMaxHeight = 480
	// terminalGripHeight is the handle on the panel's top edge.
	terminalGripHeight = 6
	// terminalHeaderHeight is the row with the tab strip and its buttons.
	terminalHeaderHeight = 32
)

// terminalSession is one running terminal: the view it draws and how it is
// closed. Tests use a fake so that no shell runs.
type terminalSession interface {
	View(c *ui.Context) ui.Element
	Close() error
}

// mygoTerminal is terminalSession of MyGo's terminal plugin.
type mygoTerminal struct{ term *terminal.Terminal }

func (t *mygoTerminal) View(c *ui.Context) ui.Element { return terminal.View(c, t.term) }

func (t *mygoTerminal) Close() error { return t.term.Close() }

// startTerminal starts the user's login shell in dir, transparent so that
// the panel's glass shows through it.
func startTerminal(dir string) (terminalSession, error) {
	term, err := terminal.New(terminal.Options{
		Dir:         dir,
		Transparent: true,
		Padding:     terminal.Padding{X: 14, Y: 8},
	})
	if err != nil {
		return nil, err
	}
	return &mygoTerminal{term: term}, nil
}

// terminalTab is one shell in a worktree's terminal panel and when it was
// last focused or typed in, so the most recently active tab can be shown
// again.
type terminalTab struct {
	session  terminalSession
	lastUsed uint64
}

// terminalGroup is the terminals of one worktree, keyed by its root.
type terminalGroup struct {
	// common is the shared Git directory of the repository this worktree
	// belongs to; every worktree of one repository has the same value.
	common string
	tabs   []terminalTab
	active int
}

// mostRecentlyActive is the index of the tab last focused or typed in.
func (g *terminalGroup) mostRecentlyActive() int {
	best := 0
	for i := 1; i < len(g.tabs); i++ {
		if g.tabs[i].lastUsed > g.tabs[best].lastUsed {
			best = i
		}
	}
	return best
}

// terminalPanel is the embedded terminal at the bottom of the review area.
// It keeps a group of terminals for every worktree they were started in;
// switching worktrees only switches which group the panel shows.
type terminalPanel struct {
	open bool
	// height is the panel's height in DIPs, grip included; 0 is
	// terminalPanelHeight. It is shared by every tab.
	height float32
	// focus asks the active terminal for the keyboard focus once, in the
	// frame after opening, switching or making a tab.
	focus bool
	// reveal scrolls the tab strip to the active tab once, in the frame
	// after opening, switching or making a tab.
	reveal bool
	// currentWorktree is the root of the worktree whose terminals the panel
	// shows.
	currentWorktree string
	// groups are the running terminals by worktree root, in the order the
	// tab strip shows them. Switching worktrees keeps every group running.
	groups map[string]*terminalGroup
	// seq stamps each focus or input, so the latest is the most recent.
	seq uint64
	// start makes a session in a directory. Tests replace it.
	start func(dir string) (terminalSession, error)
}

// panelHeight is the panel's height, the default until its grip sets one.
func (p *terminalPanel) panelHeight() float32 {
	if p.height > 0 {
		return p.height
	}
	return terminalPanelHeight
}

// group returns the terminals of the worktree the panel shows.
func (p *terminalPanel) group() *terminalGroup { return p.groupFor(p.currentWorktree) }

// groupFor returns the terminals of the worktree at root.
func (p *terminalPanel) groupFor(root string) *terminalGroup {
	if p.groups == nil {
		return nil
	}
	return p.groups[root]
}

// ensureGroup returns the terminals of the worktree at root of the
// repository identified by common, making its group when it has none yet.
func (p *terminalPanel) ensureGroup(root, common string) *terminalGroup {
	if p.groups == nil {
		p.groups = make(map[string]*terminalGroup)
	}
	g := p.groups[root]
	if g == nil {
		g = &terminalGroup{}
		p.groups[root] = g
	}
	if common != "" {
		g.common = common
	}
	return g
}

// tabCount is the number of terminals in the worktree the panel shows.
func (p *terminalPanel) tabCount() int {
	if g := p.group(); g != nil {
		return len(g.tabs)
	}
	return 0
}

// activeIndex is the active tab's index in the worktree the panel shows.
// It stays as a test seam for assertions about which tab is shown.
func (p *terminalPanel) activeIndex() int {
	if g := p.group(); g != nil {
		return g.active
	}
	return 0
}

// activeSession is the terminal the panel shows, nil when there is none.
func (p *terminalPanel) activeSession() terminalSession {
	g := p.group()
	if g == nil || g.active < 0 || g.active >= len(g.tabs) {
		return nil
	}
	return g.tabs[g.active].session
}

// stamp returns the next activity stamp.
func (p *terminalPanel) stamp() uint64 {
	p.seq++
	return p.seq
}

// touchActive marks the active terminal as the most recently active.
func (p *terminalPanel) touchActive() {
	g := p.group()
	if g == nil || g.active < 0 || g.active >= len(g.tabs) {
		return
	}
	g.tabs[g.active].lastUsed = p.stamp()
}

// activateMostRecent shows the worktree's most recently active tab and
// gives it the keyboard focus.
func (p *terminalPanel) activateMostRecent() {
	g := p.group()
	if g == nil || len(g.tabs) == 0 {
		return
	}
	g.active = g.mostRecentlyActive()
	p.focus, p.reveal = true, true
	p.touchActive()
}

// openTab starts a terminal in dir for the repository identified by common
// and makes it the active tab.
func (p *terminalPanel) openTab(dir, common string) error {
	start := p.start
	if start == nil {
		start = startTerminal
	}
	s, err := start(dir)
	if err != nil {
		return err
	}
	g := p.ensureGroup(p.currentWorktree, common)
	g.tabs = append(g.tabs, terminalTab{session: s, lastUsed: p.stamp()})
	g.active, p.focus, p.reveal = len(g.tabs)-1, true, true
	return nil
}

// switchTab shows tab i.
func (p *terminalPanel) switchTab(i int) {
	g := p.group()
	if g == nil || i < 0 || i >= len(g.tabs) || i == g.active {
		return
	}
	g.active, p.focus, p.reveal = i, true, true
	p.touchActive()
}

// closeTab ends the active terminal and shows the most recently active of
// the rest; the last one closes the panel.
func (p *terminalPanel) closeTab() {
	g := p.group()
	if g == nil || g.active < 0 || g.active >= len(g.tabs) {
		return
	}
	_ = g.tabs[g.active].session.Close()
	g.tabs = append(g.tabs[:g.active], g.tabs[g.active+1:]...)
	if len(g.tabs) == 0 {
		delete(p.groups, p.currentWorktree)
		p.hidePanel()
		return
	}
	g.active = g.mostRecentlyActive()
	p.focus, p.reveal = true, true
	p.touchActive()
}

// hidePanel hides the panel without ending any terminal.
func (p *terminalPanel) hidePanel() {
	p.open, p.focus, p.reveal = false, false, false
}

// showWorktree switches the panel to the worktree at root. Its most recently
// active terminal is shown when the panel is open; an empty worktree shows
// the empty state and starts nothing.
func (p *terminalPanel) showWorktree(root string) {
	p.currentWorktree = root
	g := p.group()
	if g == nil || len(g.tabs) == 0 {
		p.focus, p.reveal = false, false
		return
	}
	if p.open {
		p.activateMostRecent()
		return
	}
	g.active = g.mostRecentlyActive()
}

// closeGroup ends every terminal in g and forgets the worktree at root.
func (p *terminalPanel) closeGroup(root string, g *terminalGroup) {
	for _, tab := range g.tabs {
		_ = tab.session.Close()
	}
	delete(p.groups, root)
}

// closeWorktree ends every terminal of the worktree at root and hides the
// panel when that worktree is the one shown. Other worktrees' terminals
// stay running.
func (p *terminalPanel) closeWorktree(root string) {
	if g := p.groupFor(root); g != nil {
		p.closeGroup(root, g)
	}
	if p.currentWorktree == root {
		p.hidePanel()
	}
}

// closeRepository ends every terminal of the repository identified by
// common across all its worktrees, and hides the panel when the worktree
// it shows has no terminals left. Other repositories' terminals stay
// running.
func (p *terminalPanel) closeRepository(common string) {
	for root, g := range p.groups {
		if g.common == common {
			p.closeGroup(root, g)
		}
	}
	if p.group() == nil {
		p.hidePanel()
	}
}

// shutdown ends every terminal in every worktree, as when the app quits.
func (p *terminalPanel) shutdown() {
	for root, g := range p.groups {
		p.closeGroup(root, g)
	}
	p.hidePanel()
}

// Shutdown ends every terminal before the app quits.
func (u *UI) Shutdown() {
	u.term.shutdown()
}

// openWorktreeTerminals points the panel at the terminals of the open
// worktree.
func (u *UI) openWorktreeTerminals() *terminalPanel {
	p := &u.term
	if u.repo != nil {
		p.currentWorktree = u.repo.Root()
	}
	return p
}

// toggleTerminal shows or hides the embedded terminal of the open worktree.
// Hiding keeps its terminals running, and showing a worktree that already
// has terminals shows its most recently active one without making another.
// An open panel with no terminal makes one in the open worktree.
func (u *UI) toggleTerminal() {
	if u.repo == nil {
		return
	}
	p := u.openWorktreeTerminals()
	g := p.group()
	if p.open && g != nil && len(g.tabs) > 0 {
		p.hidePanel()
		return
	}
	p.open = true
	if g == nil || len(g.tabs) == 0 {
		u.newTerminalTab()
		return
	}
	p.activateMostRecent()
}

// newTerminalTab shows the panel and starts a terminal in the open worktree.
func (u *UI) newTerminalTab() {
	if u.repo == nil {
		return
	}
	p := u.openWorktreeTerminals()
	p.open, p.focus = true, true
	if err := p.openTab(u.worktreePath(""), u.repo.Common()); err != nil {
		if p.tabCount() == 0 {
			p.hidePanel()
		}
		u.notice = &notice{code: codeTerminalFailed, detail: err.Error()}
	}
}

// closeTerminalTab ends the active terminal.
func (u *UI) closeTerminalTab() {
	if !u.term.open {
		return
	}
	u.term.closeTab()
}

// cycleTerminalTab shows the tab delta places from the active one, wrapping.
func (u *UI) cycleTerminalTab(delta int) {
	p := &u.term
	g := p.group()
	if !p.open || g == nil || len(g.tabs) < 2 {
		return
	}
	n := len(g.tabs)
	p.switchTab(((g.active+delta)%n + n) % n)
}

// chromeTerminal draws the embedded terminal under the review area: a grip
// that resizes it, a tab strip with the new and close buttons, and the
// active terminal over glass.
func (u *UI) chromeTerminal(c *ui.Context, tk kitTokens) {
	p := &u.term
	ui.Column(c).FillWidth().Height(p.panelHeight()).Shrink(0).
		Material(glass.Glass{}).Border(1, tk.border).BorderWidth(1, 0, 0, 0).
		Children(func() {
			u.chromeTerminalGrip(c, tk)
			ui.Row(c).FillWidth().Height(terminalHeaderHeight).Padding(0, 8).Gap(4).
				AlignItems(ui.Center).Border(1, tk.border).BorderWidth(0, 0, 1, 0).
				KeepFocus().Children(func() {
				u.chromeTerminalTabs(c, tk)
				plus := ui.ButtonBase(c).Size(26, 26).Radius(7).Shrink(0).
					Label(u.t("terminalNew")).AlignItems(ui.Center)
				plus.Children(func() {
					ui.Icon(c, designicons.Plus()).Size(12, 12).TextColor(tk.muted)
				})
				if plus.Clicked() {
					u.newTerminalTab()
				}
				hide := ui.ButtonBase(c).Size(26, 26).Radius(7).Shrink(0).
					Label(u.t("terminalHide")).AlignItems(ui.Center)
				hide.Children(func() {
					ui.Icon(c, designicons.ChevronDown()).Size(14, 14).TextColor(tk.muted)
				})
				if hide.Clicked() {
					u.term.hidePanel()
				}
			})
			ui.Row(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
				s := p.activeSession()
				if s == nil {
					ui.Row(c).FillWidth().Grow(1).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
						ui.Text(c, u.t("terminalEmpty")).FontSize(12).TextColor(tk.muted)
					})
					return
				}
				view := s.View(c).Fill()
				if p.focus {
					// Focus, not AutoFocus: every tab draws in the same slot, so
					// switching tabs reuses the element instead of making one.
					view.Focus()
					p.focus = false
				}
				// Focus is also what a click in the terminal gives it, and
				// typing keeps it; either makes this the last active tab.
				if view.Focused() {
					p.touchActive()
				}
			})
		})
}

// chromeTerminalTabs draws one tab per terminal, the active one raised.
func (u *UI) chromeTerminalTabs(c *ui.Context, tk kitTokens) {
	p := &u.term
	g := p.group()
	if g == nil {
		return
	}
	// The strip scrolls sideways, so that tabs past one screen are reachable
	// with the trackpad and the shortcuts alike.
	ui.ScrollHorizontal(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
		closing := -1
		for i := range g.tabs {
			active := i == g.active
			label := u.t("terminalTab", "number", i+1)
			b := ui.ButtonBase(c).Height(26).Padding(0, 12).Gap(6).Radius(7).
				AlignItems(ui.Center).Shrink(0).Label(label)
			if active && p.reveal {
				// Bring the tab just chosen into view, once: in every frame it
				// would keep the user from scrolling the strip.
				b.ScrollIntoView()
				p.reveal = false
			}
			switch {
			case active:
				b.Background(tk.surf)
			case b.Hovered():
				b.Background(tk.text.Alpha(.05))
			}
			b.Children(func() {
				icon, text := tk.muted, tk.muted
				if active {
					icon, text = tk.accent, tk.text
				}
				ui.Icon(c, designicons.Terminal()).Size(13, 13).TextColor(icon)
				ui.Text(c, label).FontSize(12).TextColor(text)
				tabClose := ui.ButtonBase(c).Size(16, 16).Radius(4).Shrink(0).
					Label(u.t("terminalTabClose", "number", i+1)).AlignItems(ui.Center)
				tabClose.Children(func() {
					ui.Icon(c, designicons.Close()).Size(11, 11).TextColor(tk.muted)
				})
				if tabClose.Clicked() {
					closing = i
				}
			})
			if b.Clicked() {
				p.switchTab(i)
			}
		}
		// Closing after the loop keeps range over an unchanged tabs slice.
		if closing >= 0 {
			p.switchTab(closing)
			u.closeTerminalTab()
		}
	})
}

// chromeTerminalGrip is the handle on the panel's top edge. Dragging it up
// makes the terminal taller and dragging it down shorter, within
// terminalPanelMinHeight and terminalPanelMaxHeight.
func (u *UI) chromeTerminalGrip(c *ui.Context, tk kitTokens) {
	p := &u.term
	grip := ui.Box(c).FillWidth().Height(terminalGripHeight).Shrink(0).Cursor(ui.CursorResizeNS).KeepFocus()
	if grip.Hovered() {
		grip.Background(tk.border)
	}
	_, dy, held := grip.Dragged()
	if held && dy != 0 {
		p.height = min(max(p.panelHeight()-dy, terminalPanelMinHeight), terminalPanelMaxHeight)
	}
}
