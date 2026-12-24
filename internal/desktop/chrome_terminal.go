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

// terminalPanel is the embedded terminal at the bottom of the review area.
// It runs one terminal per tab in the open worktree, and closes them all
// when the panel is reset, as the repository or worktree changes.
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
	// tabs are the running terminals, in the order the tab strip shows
	// them; none while the panel has never opened.
	tabs []terminalSession
	// active is the tab drawn and given the keys, an index into tabs.
	active int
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

// activeSession is the terminal the panel shows, nil when there is none.
func (p *terminalPanel) activeSession() terminalSession {
	if p.active < 0 || p.active >= len(p.tabs) {
		return nil
	}
	return p.tabs[p.active]
}

// openTab starts a terminal in dir and makes it the active tab.
func (p *terminalPanel) openTab(dir string) error {
	start := p.start
	if start == nil {
		start = startTerminal
	}
	s, err := start(dir)
	if err != nil {
		return err
	}
	p.tabs = append(p.tabs, s)
	p.active, p.focus, p.reveal = len(p.tabs)-1, true, true
	return nil
}

// switchTab shows tab i.
func (p *terminalPanel) switchTab(i int) {
	if i < 0 || i >= len(p.tabs) || i == p.active {
		return
	}
	p.active, p.focus, p.reveal = i, true, true
}

// closeTab ends the active terminal and shows its neighbour; the last one
// closes the panel.
func (p *terminalPanel) closeTab() {
	if s := p.activeSession(); s != nil {
		_ = s.Close()
		p.tabs = append(p.tabs[:p.active], p.tabs[p.active+1:]...)
	}
	if len(p.tabs) == 0 {
		p.closePanel()
		return
	}
	p.active = min(p.active, len(p.tabs)-1)
	p.focus, p.reveal = true, true
}

// closePanel hides the panel and ends every terminal.
func (p *terminalPanel) closePanel() {
	p.open = false
	p.focus, p.reveal = false, false
	p.reset()
}

// reset ends every terminal, keeping the panel's state the caller sets.
func (p *terminalPanel) reset() {
	for _, s := range p.tabs {
		_ = s.Close()
	}
	p.tabs, p.active = nil, 0
}

// toggleTerminal shows or hides the embedded terminal of the open worktree.
// Hiding keeps its terminals running.
func (u *UI) toggleTerminal() {
	if u.repo == nil {
		return
	}
	p := &u.term
	if p.open {
		p.open, p.focus, p.reveal = false, false, false
		return
	}
	p.open = true
	if len(p.tabs) == 0 {
		u.newTerminalTab()
		return
	}
	p.focus, p.reveal = true, true
}

// newTerminalTab shows the panel and starts a terminal in the open worktree.
func (u *UI) newTerminalTab() {
	if u.repo == nil {
		return
	}
	p := &u.term
	p.open, p.focus = true, true
	if err := p.openTab(u.worktreePath("")); err != nil {
		if len(p.tabs) == 0 {
			p.closePanel()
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
	if !p.open || len(p.tabs) < 2 {
		return
	}
	n := len(p.tabs)
	p.switchTab(((p.active+delta)%n + n) % n)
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
					u.toggleTerminal()
				}
			})
			ui.Row(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
				s := p.activeSession()
				if s == nil {
					return
				}
				view := s.View(c).Fill()
				if p.focus {
					// Focus, not AutoFocus: every tab draws in the same slot, so
					// switching tabs reuses the element instead of making one.
					view.Focus()
					p.focus = false
				}
			})
		})
}

// chromeTerminalTabs draws one tab per terminal, the active one raised.
func (u *UI) chromeTerminalTabs(c *ui.Context, tk kitTokens) {
	p := &u.term
	// The strip scrolls sideways, so that tabs past one screen are reachable
	// with the trackpad and the shortcuts alike.
	ui.ScrollHorizontal(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
		closing := -1
		for i := range p.tabs {
			active := i == p.active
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
