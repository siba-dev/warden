package dirpicker

import (
	"github.com/siba-dev/warden/internal/theme"
)

// Keys is the chooser's key help, shown on the app's bottom line.
func Keys(t theme.Theme) string {
	return t.Keys([2]string{"space", "choose"}, [2]string{"→", "open"}, [2]string{"←", "up"}, [2]string{".", "hidden"}, [2]string{"esc", "cancel"})
}

// View draws the chooser in a frame inner cells wide, padded to m.height body rows.
func (m Model) View(t theme.Theme, inner int) string {
	head := []string{" " + t.Bold(m.dir)}
	var body []string
	if m.err != nil {
		body = append(body, " "+t.Err("✕ "+m.err.Error()))
	}
	if len(m.entries) == 0 {
		body = append(body, " "+t.Dim("(no sub-directories)"))
	}
	start := max(0, min(m.cursor-m.height/2, len(m.entries)-m.height))
	room := max(m.height-len(body), 0) // the error and empty-state lines share the rows
	for i := start; i < min(start+room, len(m.entries)); i++ {
		if i == m.cursor {
			body = append(body, t.Row(" ▸ "+m.entries[i]+"/", inner))
		} else {
			body = append(body, "   "+m.entries[i]+"/")
		}
	}
	for len(body) < m.height {
		body = append(body, "")
	}
	return t.Frame("Choose a directory", inner, head, body)
}
