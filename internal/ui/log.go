package ui

import (
	"math"
	"strings"
	"sync"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	xansi "github.com/charmbracelet/x/ansi"
)

// This file has the sbx log: what sbx printed during the last update or delete, which the
// home screen shows full size on l, live while the job runs.

// maxLogLines is how many lines the log keeps; older ones are dropped.
const maxLogLines = 2000

// jobLog collects a job's sbx output as lines. sbx writes to it from the job's goroutine
// (stdout and stderr at once), the UI reads it, so it locks.
type jobLog struct {
	mu      sync.Mutex
	lines   []string
	cur     []byte        // the line being written
	cr      bool          // a \r came last: the next byte other than \n starts the line over
	changed chan struct{} // gets a value when lines arrive and nobody has looked yet
	done    chan struct{} // closed when the job's work returned
}

func newJobLog() *jobLog {
	return &jobLog{changed: make(chan struct{}, 1), done: make(chan struct{})}
}

// Write splits p into lines. A progress bar that redraws its line with \r keeps only its last
// state; \r\n is an ordinary line end.
func (l *jobLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, b := range p {
		switch {
		case b == '\n':
			l.push()
		case b == '\r':
			l.cr = true
		default:
			if l.cr {
				l.cur, l.cr = l.cur[:0], false
			}
			l.cur = append(l.cur, b)
		}
	}
	select {
	case l.changed <- struct{}{}:
	default:
	}
	return len(p), nil
}

func (l *jobLog) push() {
	l.lines = append(l.lines, clean(string(l.cur)))
	if n := len(l.lines) - maxLogLines; n > 0 {
		l.lines = append(l.lines[:0:0], l.lines[n:]...)
	}
	l.cur, l.cr = l.cur[:0], false
}

// snapshot is every line so far, the unfinished one included.
func (l *jobLog) snapshot() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := append([]string(nil), l.lines...)
	if len(l.cur) > 0 {
		out = append(out, clean(string(l.cur)))
	}
	return out
}

// clean drops escape sequences (colours, cursor moves) and other control characters, so a line
// cannot break the frame it is drawn in.
func clean(s string) string {
	s = strings.ReplaceAll(xansi.Strip(s), "\t", "    ")
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s)
}

// logMsg says log l has new lines (or its job finished), so the view is drawn again.
type logMsg struct{ l *jobLog }

// waitLog waits until log l changes or its job finishes.
func waitLog(l *jobLog) tea.Cmd {
	return func() tea.Msg {
		select {
		case <-l.changed:
		case <-l.done:
		}
		return logMsg{l}
	}
}

func (l *jobLog) finished() bool {
	select {
	case <-l.done:
		return true
	default:
		return false
	}
}

// logged keeps waiting for the current log while its job runs.
func (m Model) logged(msg logMsg) (tea.Model, tea.Cmd) {
	if msg.l != m.log || msg.l.finished() {
		return m, nil
	}
	return m, waitLog(msg.l)
}

// openLog shows the log of the running or last job.
func (m *Model) openLog() {
	if m.log == nil {
		m.status = m.th.Dim("No sbx log yet: it shows what sbx prints while a sandbox is updated or deleted.")
		return
	}
	m.logOpen, m.logBack = true, 0
}

func (m Model) logKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	w, avail := m.size()
	height := logHeight(avail)
	page := max(height-1, 1)
	switch msg.String() {
	case "esc", "l":
		m.logOpen = false
	case "up", "k":
		m.logBack++
	case "down", "j":
		m.logBack--
	case "pgup", "b":
		m.logBack += page
	case "pgdown", "space", "f":
		m.logBack -= page
	case "home", "g":
		m.logBack = math.MaxInt
	case "end", "G":
		m.logBack = 0
	}
	m.logBack = max(min(m.logBack, len(m.logRows(w-2))-height), 0)
	return m, nil
}

// logHeight is how many log rows fit in avail rows: less the borders, the head and its divider.
func logHeight(avail int) int { return max(avail-4, 1) }

// logRows are the log's lines wrapped to a frame inner cells wide.
func (m Model) logRows(inner int) []string {
	t := m.th
	var rows []string
	for _, l := range m.log.snapshot() {
		style := t.Dim
		if strings.HasPrefix(l, "$ sbx ") {
			style = t.Accented
		}
		for _, part := range strings.Split(lipgloss.Wrap(l, max(inner-2, 1), " /"), "\n") {
			rows = append(rows, " "+style(part))
		}
	}
	return rows
}

// logView draws the log full size, wrapped to the frame. It follows the end unless scrolled
// back (logBack rows from the end).
func (m Model) logView(w, avail int) string {
	t := m.th
	inner := w - 2
	rows := m.logRows(inner)
	if len(rows) == 0 {
		rows = []string{" " + t.Dim("sbx has printed nothing yet.")}
	}
	height := logHeight(avail)
	back := min(m.logBack, max(len(rows)-height, 0))
	end := len(rows) - back
	rows = rows[max(end-height, 0):end]
	for len(rows) < height {
		rows = append(rows, "")
	}
	head := " " + m.logTitle
	switch {
	case m.job != nil && m.log != nil && !m.log.finished():
		head += " " + t.Warn("◐ running…")
	case m.logResult != "":
		head += " " + m.logResult
	}
	if back > 0 {
		head += t.Dim(" · scrolled back; G for the end")
	}
	return t.Frame("sbx log", inner, []string{head}, rows)
}
