package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

type mode int

const (
	modeNormal mode = iota
	modeInput
	modeConfirm
	modeHelp
)

type tab struct {
	dir       string
	entries   []entry
	cursor    int
	offset    int
	sel       map[string]bool
	filterRe  *regexp.Regexp
	filterSrc string
	findRe    *regexp.Regexp
	findSrc   string
	err       string
}

func newTab(dir string) *tab { return &tab{dir: dir, sel: map[string]bool{}} }

func (t *tab) reload(hidden bool) {
	t.err = ""
	var es []entry
	var err error
	if t.findRe != nil {
		es, err = findFiles(t.dir, t.findRe, hidden)
	} else {
		es, err = listDir(t.dir, hidden, t.filterRe)
	}
	if err != nil {
		t.err = err.Error()
	}
	t.entries = es
	exist := make(map[string]bool, len(es))
	for _, e := range es {
		exist[e.path] = true
	}
	for p := range t.sel {
		if !exist[p] {
			delete(t.sel, p)
		}
	}
}

func (t *tab) fix(rows int) {
	if t.cursor >= len(t.entries) {
		t.cursor = len(t.entries) - 1
	}
	if t.cursor < 0 {
		t.cursor = 0
	}
	if t.cursor < t.offset {
		t.offset = t.cursor
	}
	if t.cursor >= t.offset+rows {
		t.offset = t.cursor - rows + 1
	}
	if t.offset < 0 {
		t.offset = 0
	}
}

func (t *tab) curEntry() (entry, bool) {
	if t.cursor >= 0 && t.cursor < len(t.entries) {
		return t.entries[t.cursor], true
	}
	return entry{}, false
}

func (t *tab) focus(path string) {
	for i, e := range t.entries {
		if e.path == path {
			t.cursor = i
			return
		}
	}
}

func (t *tab) clearView() {
	t.filterRe, t.filterSrc = nil, ""
	t.findRe, t.findSrc = nil, ""
}

type pane struct {
	tabs []*tab
	cur  int
}

func (p *pane) t() *tab { return p.tabs[p.cur] }

type confirmState struct {
	title  string
	lines  []string
	action func() (string, bool)
}

type model struct {
	panes  [2]*pane
	active int
	w, h   int
	hidden bool
	mode   mode
	prompt string
	input  string
	kind   string
	bulk   string
	status string
	isErr  bool
	cf     confirmState
}

func newModel(left, right string) *model {
	m := &model{}
	for i, d := range []string{left, right} {
		t := newTab(d)
		t.reload(false)
		m.panes[i] = &pane{tabs: []*tab{t}}
	}
	return m
}

func (m *model) Init() tea.Cmd { return nil }

func (m *model) rows() int {
	r := m.h - 7
	if r < 3 {
		r = 3
	}
	return r
}

func (m *model) ok(s string)   { m.status, m.isErr = s, false }
func (m *model) fail(s string) { m.status, m.isErr = s, true }

func (m *model) refresh() {
	for _, p := range m.panes {
		p.t().reload(m.hidden)
		p.t().fix(m.rows())
	}
}

func (m *model) ask(kind, prompt, initial string) {
	m.mode, m.kind, m.prompt, m.input = modeInput, kind, prompt, initial
}

func targets(t *tab) []string {
	if len(t.sel) > 0 {
		out := make([]string, 0, len(t.sel))
		for p := range t.sel {
			out = append(out, p)
		}
		sort.Strings(out)
		return out
	}
	if e, ok := t.curEntry(); ok {
		return []string{e.path}
	}
	return nil
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
	case tea.KeyMsg:
		switch m.mode {
		case modeInput:
			return m.keyInput(msg)
		case modeConfirm:
			return m.keyConfirm(msg)
		case modeHelp:
			m.mode = modeNormal
			return m, nil
		}
		return m.keyNormal(msg)
	}
	return m, nil
}

func (m *model) chdir(t *tab, dir string) {
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		m.fail("Not a directory: " + dir)
		return
	}
	t.dir = dir
	t.clearView()
	t.sel = map[string]bool{}
	t.cursor, t.offset = 0, 0
	t.reload(m.hidden)
}

func (m *model) goParent(t *tab) {
	if t.findRe != nil || t.filterRe != nil {
		t.clearView()
		t.reload(m.hidden)
		return
	}
	parent := filepath.Dir(t.dir)
	if parent == t.dir {
		return
	}
	prev := t.dir
	m.chdir(t, parent)
	t.focus(prev)
}

func (m *model) open(t *tab) {
	e, ok := t.curEntry()
	if !ok {
		return
	}
	if t.findRe != nil {
		dir := e.path
		if !e.isDir {
			dir = filepath.Dir(e.path)
		}
		m.chdir(t, dir)
		if !e.isDir {
			t.focus(e.path)
		}
		return
	}
	if e.isDir {
		m.chdir(t, e.path)
	}
}

func (m *model) keyNormal(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	m.status = ""
	k := msg.String()
	t := m.panes[m.active].t()
	rows := m.rows()

	switch k {
	case "ctrl+c", "q":
		return m, tea.Quit
	case "?":
		m.mode = modeHelp
	case "tab", "shift+tab":
		m.active = 1 - m.active
	case "up", "k":
		t.cursor--
	case "down", "j":
		t.cursor++
	case "pgup":
		t.cursor -= rows
	case "pgdown":
		t.cursor += rows
	case "home":
		t.cursor = 0
	case "end":
		t.cursor = len(t.entries) - 1
	case "left", "h", "backspace":
		m.goParent(t)
	case "right", "l", "enter":
		m.open(t)
	case " ":
		if e, ok := t.curEntry(); ok {
			if t.sel[e.path] {
				delete(t.sel, e.path)
			} else {
				t.sel[e.path] = true
			}
			t.cursor++
		}
	case "a":
		if len(t.sel) == len(t.entries) {
			t.sel = map[string]bool{}
		} else {
			for _, e := range t.entries {
				t.sel[e.path] = true
			}
		}
	case "u":
		t.sel = map[string]bool{}
	case "esc":
		if t.findRe != nil || t.filterRe != nil {
			t.clearView()
			t.reload(m.hidden)
		}
	case ".":
		m.hidden = !m.hidden
		m.refresh()
	case "ctrl+r":
		m.refresh()
		m.ok("Refreshed")
	case "~":
		if home, err := os.UserHomeDir(); err == nil {
			m.chdir(t, home)
		}
	case "=":
		m.chdir(m.panes[1-m.active].t(), t.dir)
	case "c":
		m.transfer(false)
	case "m":
		m.transfer(true)
	case "d", "delete":
		m.askDelete()
	case "r":
		if e, ok := t.curEntry(); ok {
			m.ask("rename", "Rename:", e.name)
		}
	case "e", "E":
		n := len(targets(t))
		if n == 0 {
			m.fail("Nothing selected")
		} else if k == "e" {
			m.ask("ext", fmt.Sprintf("Set extension on %d item(s) (replaces old):", n), ".mhtml")
		} else {
			m.ask("append", fmt.Sprintf("Append extension to %d item(s):", n), ".mhtml")
		}
	case "b":
		if len(targets(t)) == 0 {
			m.fail("Nothing selected")
		} else {
			m.ask("bulk1", "Regex to match in names:", "")
		}
	case "n":
		m.ask("mkdir", "New folder name:", "")
	case "g":
		m.ask("goto", "Go to path:", t.dir)
	case "/":
		m.ask("filter", "Filter this folder (regex, case-insensitive):", t.filterSrc)
	case "f":
		m.ask("find", "Find recursively (regex on names):", "")
	case "t":
		p := m.panes[m.active]
		nt := newTab(t.dir)
		nt.reload(m.hidden)
		p.tabs = append(p.tabs, nt)
		p.cur = len(p.tabs) - 1
	case "w":
		p := m.panes[m.active]
		if len(p.tabs) > 1 {
			p.tabs = append(p.tabs[:p.cur], p.tabs[p.cur+1:]...)
			if p.cur >= len(p.tabs) {
				p.cur = len(p.tabs) - 1
			}
		}
	case "[", "]":
		p := m.panes[m.active]
		if k == "[" {
			p.cur = (p.cur + len(p.tabs) - 1) % len(p.tabs)
		} else {
			p.cur = (p.cur + 1) % len(p.tabs)
		}
		p.t().reload(m.hidden)
	}
	m.panes[m.active].t().fix(rows)
	return m, nil
}

func (m *model) keyInput(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyCtrlC:
		return m, tea.Quit
	case tea.KeyEsc:
		m.mode = modeNormal
		m.ok("Cancelled")
	case tea.KeyEnter:
		m.submit()
	case tea.KeyBackspace:
		r := []rune(m.input)
		if len(r) > 0 {
			m.input = string(r[:len(r)-1])
		}
	case tea.KeySpace:
		m.input += " "
	case tea.KeyRunes:
		m.input += string(msg.Runes)
	}
	return m, nil
}

func (m *model) keyConfirm(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "y", "Y", "enter":
		s, bad := m.cf.action()
		m.mode = modeNormal
		m.refresh()
		if bad {
			m.fail(s)
		} else {
			m.ok(s)
		}
	default:
		m.mode = modeNormal
		m.ok("Cancelled")
	}
	return m, nil
}

func normExt(v string) string {
	v = strings.TrimLeft(strings.TrimSpace(v), ".")
	if v == "" || strings.ContainsAny(v, `/\`) {
		return ""
	}
	return "." + v
}

func (m *model) submit() {
	val := strings.TrimSpace(m.input)
	kind := m.kind
	m.mode = modeNormal
	t := m.panes[m.active].t()

	switch kind {
	case "rename":
		e, ok := t.curEntry()
		if !ok {
			return
		}
		if val == e.name {
			m.ok("Unchanged")
			return
		}
		if val == "" || strings.ContainsAny(val, `/\`) {
			m.fail("Invalid name")
			return
		}
		to := filepath.Join(filepath.Dir(e.path), val)
		if _, err := os.Lstat(to); err == nil {
			m.fail("Already exists: " + val)
			return
		}
		if err := os.Rename(e.path, to); err != nil {
			m.fail(err.Error())
			return
		}
		m.refresh()
		t.focus(to)
		m.ok("Renamed to " + val)

	case "ext", "append":
		ext := normExt(val)
		if ext == "" {
			m.fail("Invalid extension")
			return
		}
		var f func(string, bool) string
		if kind == "ext" {
			f = func(name string, isDir bool) string {
				if isDir {
					return name
				}
				base := strings.TrimSuffix(name, filepath.Ext(name))
				if base == "" {
					base = name
				}
				return base + ext
			}
		} else {
			f = func(name string, isDir bool) string {
				if isDir || strings.HasSuffix(strings.ToLower(name), strings.ToLower(ext)) {
					return name
				}
				return name + ext
			}
		}
		ops, skipped := buildRenames(targets(t), f)
		m.confirmRenames(ops, skipped)

	case "bulk1":
		re, err := regexp.Compile(val)
		if val == "" || err != nil {
			m.fail("Bad regex")
			return
		}
		m.bulk = val
		_ = re
		m.ask("bulk2", "Replace with (use $1, $2 for groups):", "")

	case "bulk2":
		re, err := regexp.Compile(m.bulk)
		if err != nil {
			m.fail("Bad regex")
			return
		}
		repl := m.input
		ops, skipped := buildRenames(targets(t), func(name string, _ bool) string {
			return re.ReplaceAllString(name, repl)
		})
		m.confirmRenames(ops, skipped)

	case "mkdir":
		if val == "" || strings.ContainsAny(val, `/\`) {
			m.fail("Invalid name")
			return
		}
		if t.findRe != nil {
			m.fail("Leave find mode first (Esc)")
			return
		}
		p := filepath.Join(t.dir, val)
		if err := os.Mkdir(p, 0o755); err != nil {
			m.fail(err.Error())
			return
		}
		m.refresh()
		t.focus(p)
		m.ok("Created " + val)

	case "goto":
		p := val
		if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
			if home, err := os.UserHomeDir(); err == nil {
				p = filepath.Join(home, p[1:])
			}
		}
		if !filepath.IsAbs(p) {
			p = filepath.Join(t.dir, p)
		}
		m.chdir(t, filepath.Clean(p))

	case "filter":
		if val == "" {
			t.filterRe, t.filterSrc = nil, ""
		} else {
			re, err := regexp.Compile("(?i)" + val)
			if err != nil {
				m.fail("Bad regex: " + err.Error())
				return
			}
			t.filterRe, t.filterSrc = re, val
		}
		t.findRe, t.findSrc = nil, ""
		t.cursor, t.offset = 0, 0
		t.reload(m.hidden)
		m.ok(fmt.Sprintf("%d match(es)", len(t.entries)))

	case "find":
		re, err := regexp.Compile("(?i)" + val)
		if val == "" || err != nil {
			m.fail("Bad regex")
			return
		}
		t.findRe, t.findSrc = re, val
		t.filterRe, t.filterSrc = nil, ""
		t.cursor, t.offset = 0, 0
		t.reload(m.hidden)
		m.ok(fmt.Sprintf("Found %d item(s) — Enter jumps to it, Esc leaves find", len(t.entries)))
	}
}

func (m *model) confirmRenames(ops []rop, skipped int) {
	if len(ops) == 0 {
		m.fail(fmt.Sprintf("Nothing to rename (%d skipped)", skipped))
		return
	}
	var lines []string
	for i, o := range ops {
		if i >= 10 {
			lines = append(lines, fmt.Sprintf("… and %d more", len(ops)-10))
			break
		}
		lines = append(lines, filepath.Base(o.from)+"  →  "+filepath.Base(o.to))
	}
	if skipped > 0 {
		lines = append(lines, "", fmt.Sprintf("%d skipped (name clash or invalid)", skipped))
	}
	m.cf = confirmState{
		title: fmt.Sprintf("Rename %d item(s)?", len(ops)),
		lines: lines,
		action: func() (string, bool) {
			done, bad := 0, 0
			for _, o := range ops {
				if err := os.Rename(o.from, o.to); err != nil {
					bad++
				} else {
					done++
				}
			}
			return fmt.Sprintf("Renamed %d, failed %d", done, bad), bad > 0
		},
	}
	m.mode = modeConfirm
}

func (m *model) askDelete() {
	paths := targets(m.panes[m.active].t())
	if len(paths) == 0 {
		return
	}
	var lines []string
	for i, p := range paths {
		if i >= 10 {
			lines = append(lines, fmt.Sprintf("… and %d more", len(paths)-10))
			break
		}
		lines = append(lines, filepath.Base(p))
	}
	lines = append(lines, "", "This cannot be undone.")
	m.cf = confirmState{
		title: fmt.Sprintf("Delete %d item(s)?", len(paths)),
		lines: lines,
		action: func() (string, bool) {
			done, bad := 0, 0
			for _, p := range paths {
				if err := os.RemoveAll(p); err != nil {
					bad++
				} else {
					done++
				}
			}
			return fmt.Sprintf("Deleted %d, failed %d", done, bad), bad > 0
		},
	}
	m.mode = modeConfirm
}

func (m *model) transfer(move bool) {
	src := m.panes[m.active].t()
	dst := m.panes[1-m.active].t()
	paths := targets(src)
	if len(paths) == 0 {
		m.fail("Nothing selected")
		return
	}
	if dst.findRe != nil {
		m.fail("Other pane is in find mode (Esc there first)")
		return
	}
	done, bad := 0, 0
	lastErr := ""
	for _, p := range paths {
		if move && filepath.Dir(p) == dst.dir {
			continue
		}
		target := uniquePath(filepath.Join(dst.dir, filepath.Base(p)))
		var err error
		if move {
			err = movePath(p, target)
		} else {
			err = copyPath(p, target)
		}
		if err != nil {
			bad++
			lastErr = err.Error()
		} else {
			done++
		}
	}
	src.sel = map[string]bool{}
	m.refresh()
	verb := "Copied"
	if move {
		verb = "Moved"
	}
	if bad > 0 {
		m.fail(fmt.Sprintf("%s %d, failed %d (%s)", verb, done, bad, lastErr))
	} else {
		m.ok(fmt.Sprintf("%s %d item(s) → %s", verb, done, dst.dir))
	}
}
