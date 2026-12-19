package launch

import (
	"io"
	"strings"
	"sync"

	"charm.land/lipgloss/v2"

	"github.com/siba-dev/warden/internal/config"
	"github.com/siba-dev/warden/internal/kitsync"
	"github.com/siba-dev/warden/internal/theme"
)

// Console is what warden prints on the terminal while it launches a sandbox, the same for
// `warden run` and the TUI's enter: a title chip, the sandbox and its profile, progress lines
// and the question whether to update an out-of-date sandbox.
type Console struct {
	T   theme.Theme
	In  io.Reader // where an answer is read
	Out io.Writer
	Ask bool // In is a terminal someone can answer on; without one, nothing is asked
}

func (c Console) println(s string) { lipgloss.Fprintln(c.Out, s) }

// Header prints the title chip and the plan: the sandbox name, directory and profile.
func (c Console) Header(p Plan) {
	c.println("\n" + c.T.Chip("run") + "\n")
	c.println(" " + c.T.Accented(p.Spec.Name) + "  " + c.T.Dim(config.Tilde(p.Dir)+" · profile "+p.Profile.Name))
	c.println("")
}

// Say prints one progress line.
func (c Console) Say(s string) { c.println(" " + c.T.Dim(s)) }

// Options are launch options that report through this console, ask it about updates and
// show sbx's output while it removes a sandbox or builds a kit.
func (c Console) Options() Options {
	return Options{Say: c.Say, Update: c.AskUpdate, Log: &lockedWriter{w: c.Out}}
}

// lockedWriter lets sbx's stdout and stderr write to one writer at once.
type lockedWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

// AskUpdate lists what changed in an out-of-date sandbox and asks whether to update
// (recreate) it before attaching. Without a terminal to ask on, it attaches as it is.
func (c Console) AskUpdate(name string, st kitsync.Status, running bool) bool {
	t := c.T
	c.println("")
	c.println(" " + t.Warn("⟳ ") + t.Bold(name) + " is out of date with its profile:")
	for _, ch := range st.Changes {
		c.println("   " + t.Dim("· "+config.Tilde(ch.String())))
	}
	if !c.Ask {
		c.println(" " + t.Dim("Not asking without a terminal; attaching to it as it is. Update it in warden with u."))
		c.println("")
		return false
	}
	warn := "Updating removes it and creates it again: everything outside the workspace is lost."
	if running {
		warn += " It is running and will be stopped."
	}
	c.println(" " + t.Warn(warn))
	lipgloss.Fprint(c.Out, " "+t.Warn("? ")+"Update "+t.Bold(name)+" now? "+t.Dim("[y/N] "))
	a := strings.ToLower(strings.TrimSpace(ReadLine(c.In)))
	c.println("")
	return a == "y" || a == "yes"
}
