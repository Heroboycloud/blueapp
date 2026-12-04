package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"
)

var (
	cTitle   = lipgloss.Color("27")
	cBright  = lipgloss.Color("39")
	cDim     = lipgloss.Color("24")
	cDir     = lipgloss.Color("75")
	cFile    = lipgloss.Color("252")
	cSel     = lipgloss.Color("51")
	cCursor  = lipgloss.Color("33")
	cWhite   = lipgloss.Color("231")
	cErr     = lipgloss.Color("160")
	cStatus  = lipgloss.Color("25")
	titleSt  = lipgloss.NewStyle().Background(cTitle).Foreground(cWhite).Bold(true)
	hintSt   = lipgloss.NewStyle().Foreground(cDir)
	pathSt   = lipgloss.NewStyle().Foreground(cBright).Bold(true)
	dimSt    = lipgloss.NewStyle().Foreground(cDim)
	statusSt = lipgloss.NewStyle().Background(cStatus).Foreground(cWhite)
	errSt    = lipgloss.NewStyle().Background(cErr).Foreground(cWhite)
	inputSt  = lipgloss.NewStyle().Background(cTitle).Foreground(cWhite).Bold(true)
)

func fit(s string, n int) string {
	if n <= 0 {
		return ""
	}
	s = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return ' '
		}
		return r
	}, s)
	if runewidth.StringWidth(s) > n {
		s = runewidth.Truncate(s, n, "…")
	}
	return runewidth.FillRight(s, n)
}

func fitLeft(s string, n int) string {
	if runewidth.StringWidth(s) <= n {
		return runewidth.FillRight(s, n)
	}
	r := []rune(s)
	w, i := 0, len(r)
	for i > 0 {
		rw := runewidth.RuneWidth(r[i-1])
		if w+rw > n-1 {
			break
		}
		w += rw
		i--
	}
	return runewidth.FillRight("…"+string(r[i:]), n)
}

func (m *model) View() string {
	if m.w < 30 || m.h < 10 {
		return "Terminal too small — please enlarge it."
	}
	rows := m.rows()
	title := titleSt.Width(m.w).Render(fit(" ◆ BLUE COMMANDER  ·  dual-pane file manager  ·  ? help", m.w))
	bodyH := m.h - 3

	var body string
	switch m.mode {
	case modeConfirm:
		body = lipgloss.Place(m.w, bodyH, lipgloss.Center, lipgloss.Center, m.confirmBox())
	case modeHelp:
		body = lipgloss.Place(m.w, bodyH, lipgloss.Center, lipgloss.Center, m.helpBox())
	default:
		lw := m.w / 2
		rw := m.w - lw
		body = lipgloss.JoinHorizontal(lipgloss.Top,
			m.renderPane(0, lw-2, rows), m.renderPane(1, rw-2, rows))
	}

	var status string
	switch {
	case m.mode == modeInput:
		status = inputSt.Width(m.w).Render(fit(" "+m.prompt+" "+m.input+"█", m.w))
	case m.status != "":
		st := statusSt
		if m.isErr {
			st = errSt
		}
		status = st.Width(m.w).Render(fit(" "+m.status, m.w))
	default:
		t := m.panes[m.active].t()
		hid := "hidden: off"
		if m.hidden {
			hid = "hidden: on"
		}
		status = statusSt.Width(m.w).Render(fit(
			fmt.Sprintf(" %d items · %d selected · %s", len(t.entries), len(t.sel), hid), m.w))
	}
	hints := hintSt.Render(fit(" Tab pane  Space sel  a all  c copy  m move  d del  r rename  e ext  b regex-rename  / filter  f find  t tab", m.w))
	return strings.Join([]string{title, body, status, hints}, "\n")
}

func (m *model) renderPane(idx, inner, rows int) string {
	p := m.panes[idx]
	t := p.t()
	active := idx == m.active
	t.fix(rows)

	lines := make([]string, 0, rows+2)
	lines = append(lines, m.tabBar(p, inner, active))

	info := t.dir
	if t.findRe != nil {
		info = "find /" + t.findSrc + "/ in " + t.dir
	} else if t.filterSrc != "" {
		info = t.dir + "  filter:/" + t.filterSrc + "/"
	}
	lines = append(lines, pathSt.Render(fitLeft(info, inner)))

	for i := t.offset; i < t.offset+rows; i++ {
		switch {
		case i < len(t.entries):
			lines = append(lines, m.row(t, i, active, inner))
		case i == 0 && t.err != "":
			lines = append(lines, errSt.Render(fit(" "+t.err, inner)))
		case i == 0:
			lines = append(lines, dimSt.Render(fit("  (empty)", inner)))
		default:
			lines = append(lines, strings.Repeat(" ", inner))
		}
	}

	bc := cDim
	if active {
		bc = cBright
	}
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(bc).
		Width(inner).Height(rows + 2).
		Render(strings.Join(lines, "\n"))
}

func (m *model) tabBar(p *pane, inner int, active bool) string {
	var sb strings.Builder
	used := 0
	for i, tb := range p.tabs {
		label := fmt.Sprintf(" %d:%s ", i+1, fit(filepath.Base(tb.dir), 12))
		label = strings.TrimRight(label, " ") + " "
		w := runewidth.StringWidth(label)
		if used+w+1 > inner {
			break
		}
		st := lipgloss.NewStyle().Foreground(cDir)
		if i == p.cur {
			bg := cDim
			if active {
				bg = cCursor
			}
			st = lipgloss.NewStyle().Background(bg).Foreground(cWhite).Bold(true)
		}
		sb.WriteString(st.Render(label))
		sb.WriteString(" ")
		used += w + 1
	}
	if used < inner {
		sb.WriteString(strings.Repeat(" ", inner-used))
	}
	return sb.String()
}

func (m *model) row(t *tab, i int, active bool, inner int) string {
	e := t.entries[i]
	mark, icon := "  ", "· "
	if t.sel[e.path] {
		mark = "● "
	}
	size := humanSize(e.size)
	if e.isDir {
		icon, size = "▸ ", "<DIR>"
	}
	const sizeW = 9
	nameW := inner - 4 - sizeW
	if nameW < 4 {
		nameW = 4
	}
	text := fit(mark+icon+fit(e.name, nameW)+runewidth.FillLeft(size, sizeW), inner)

	st := lipgloss.NewStyle().Foreground(cFile)
	if e.isDir {
		st = lipgloss.NewStyle().Foreground(cDir).Bold(true)
	}
	if t.sel[e.path] {
		st = lipgloss.NewStyle().Foreground(cSel).Bold(true)
	}
	if i == t.cursor {
		bg := cDim
		if active {
			bg = cCursor
		}
		st = lipgloss.NewStyle().Background(bg).Foreground(cWhite).Bold(true)
	}
	return st.Render(text)
}

func (m *model) boxWidth() int {
	w := m.w - 6
	if w > 76 {
		w = 76
	}
	if w < 20 {
		w = 20
	}
	return w
}

func (m *model) confirmBox() string {
	w := m.boxWidth()
	var sb strings.Builder
	sb.WriteString(pathSt.Render(fit(m.cf.title, w-6)) + "\n\n")
	for _, l := range m.cf.lines {
		sb.WriteString(lipgloss.NewStyle().Foreground(cFile).Render(fit(l, w-6)) + "\n")
	}
	sb.WriteString("\n" + hintSt.Render("[y] yes    [n] no"))
	return lipgloss.NewStyle().Border(lipgloss.DoubleBorder()).BorderForeground(cBright).
		Padding(1, 2).Render(sb.String())
}

func (m *model) helpBox() string {
	help := []string{
		"NAVIGATE",
		"  ↑/↓ j/k  move        PgUp/PgDn/Home/End",
		"  →/l/Enter  open     ←/h/Backspace  up / leave filter",
		"  Tab  switch pane    ~ home    g go to path    = mirror dir",
		"SELECT",
		"  Space  toggle       a  all/none      u  clear",
		"FILE OPS (act on selection, or the item under cursor)",
		"  c copy → other pane      m move → other pane",
		"  d delete                 r rename one    n new folder",
		"  e  set extension (replace)   E  append extension",
		"  b  regex rename (find, then replacement with $1)",
		"SEARCH",
		"  /  filter this folder (regex)    f  find recursively",
		"  Esc  leave filter / find         .  show hidden",
		"TABS (per pane)",
		"  t new   w close   [ ] previous / next",
		"OTHER   Ctrl+R refresh    q quit",
		"",
		"Press any key to close",
	}
	w := m.boxWidth()
	var sb strings.Builder
	for _, l := range help {
		st := lipgloss.NewStyle().Foreground(cFile)
		if l != "" && l[0] != ' ' {
			st = pathSt
		}
		sb.WriteString(st.Render(fit(l, w-6)) + "\n")
	}
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(cBright).
		Padding(0, 2).Render(strings.TrimRight(sb.String(), "\n"))
}
