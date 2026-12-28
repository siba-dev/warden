package main

import (
	"bufio"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"runtime/debug"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/term"

	"github.com/siba-dev/warden/internal/config"
	"github.com/siba-dev/warden/internal/logfile"
	"github.com/siba-dev/warden/internal/sbx"
	"github.com/siba-dev/warden/internal/theme"
	"github.com/siba-dev/warden/internal/ui"
)

func main() {
	c := newCLI()
	logs := logfile.Open(version(), os.Args[1:])
	err := run(c, os.Args[1:])
	if err != nil {
		slog.Error("warden exited", "error", err.Error())
	}
	_ = logs.Close()
	if err != nil {
		var code exitCode
		if errors.As(err, &code) {
			os.Exit(int(code))
		}
		c.fail(err)
		os.Exit(1)
	}
}

func run(c cli, args []string) error {
	switch {
	case len(args) == 0:
		store, err := config.Open()
		if err != nil {
			return err
		}
		_, err = tea.NewProgram(ui.New(store, sbx.Exec{})).Run()
		return err
	case isHelp(args[0]) || (args[0] == "reset" && len(args) == 2 && isHelp(args[1])):
		c.help()
		return nil
	case len(args) == 1 && (args[0] == "--version" || args[0] == "version"):
		fmt.Println("warden", version())
		return nil
	case args[0] == "run":
		ra, err := parseRun(args[1:])
		if err != nil {
			return err
		}
		if ra.help {
			c.help()
			return nil
		}
		return c.run(ra)
	case args[0] == "reset" && len(args) <= 2 && (len(args) == 1 || args[1] == "-y" || args[1] == "--yes"):
		return c.reset(len(args) == 2)
	default:
		return fmt.Errorf("unknown arguments %q\n\n%s\n\n %s", strings.Join(args, " "), c.usage(), c.t.Dim("Run warden --help for details."))
	}
}

// cli prints warden's non-TUI output in the same theme as the TUI.
type cli struct{ t theme.Theme }

func newCLI() cli {
	dark := true // only ask the terminal when both ends are one; a pipe would never answer
	if term.IsTerminal(os.Stdin.Fd()) && term.IsTerminal(os.Stdout.Fd()) {
		dark = lipgloss.HasDarkBackground(os.Stdin, os.Stdout)
	}
	return cli{theme.New(dark)}
}

// header prints the title chip and a blank line.
func (c cli) header(title string) { lipgloss.Println("\n" + c.t.Chip(title) + "\n") }

// result prints indented lines, then a blank line.
func (c cli) result(lines ...string) {
	for _, l := range lines {
		lipgloss.Println(" " + l)
	}
	lipgloss.Println()
}

func (c cli) fail(err error) {
	lipgloss.Fprintln(os.Stderr, "\n "+c.t.Err("✕ ")+c.t.Err(strings.SplitN(err.Error(), "\n", 2)[0]))
	if _, rest, ok := strings.Cut(err.Error(), "\n"); ok {
		lipgloss.Fprintln(os.Stderr, strings.TrimRight(rest, "\n")+"\n")
	}
}

func isHelp(a string) bool { return a == "-h" || a == "--help" || a == "help" }

// table renders aligned rows of (left, right), the left column in the accent colour.
func (c cli) table(rows [][2]string) string {
	width := 22
	for _, r := range rows {
		width = max(width, len(r[0])+2)
	}
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = "   " + c.t.Accented(fmt.Sprintf("%-*s", width, r[0])) + c.t.Dim(r[1])
	}
	return strings.Join(out, "\n")
}

func (c cli) usage() string {
	return " " + c.t.Bold("Usage") + "\n" + c.table([][2]string{
		{"warden", "open the TUI"},
		{"warden run [DIR|PROJECT]", "launch a sandbox and attach to its agent (see Run)"},
		{"warden reset [-y]", "delete warden's config (saved projects, kits and profiles)"},
		{"warden help", "show this help"},
		{"warden version", "show the version (also --version)"},
	})
}

// help prints the full help text; it is also what -h and --help show.
func (c cli) help() {
	c.header("warden")
	lipgloss.Print(" Launch and manage Docker sandboxes (sbx) from saved profiles, one project directory at a time.\n\n")
	lipgloss.Print(c.usage() + "\n\n")
	lipgloss.Print(" " + c.t.Bold("Flags") + "\n" + c.table([][2]string{
		{"-h, --help", "show this help (also works after reset)"},
		{"-p, --profile NAME", "with run: the profile to use (required for a directory that is not a project)"},
		{"-y, --yes", "with reset: skip the confirmation prompt"},
	}) + "\n\n")
	lipgloss.Print(" " + c.t.Bold("Run") + "\n" + c.table([][2]string{
		{"warden run", "the current directory, with its project's profile"},
		{"warden run warden", "the project whose folder is named warden"},
		{"warden run ~/x -p Dev", "any directory, with profile Dev"},
		{"warden run . -- --continue", "pass --continue to the agent"},
	}) + "\n\n")
	lipgloss.Print(" " + c.t.Dim("Config: "+configHint()) + "\n")
	lipgloss.Print(" " + c.t.Dim("Log:    "+logHint()) + "\n\n")
}

func configHint() string {
	dir, err := config.ConfigDir()
	if err != nil {
		return "unknown"
	}
	return config.Tilde(dir) + "/config.json"
}

func logHint() string {
	p, err := logfile.Path()
	if err != nil {
		return "off (no cache folder)"
	}
	return config.Tilde(p)
}

func (c cli) reset(yes bool) error {
	dir, err := config.ConfigDir()
	if err != nil {
		return err
	}
	c.header("reset")
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		c.result(c.t.Dim("○ ")+"Nothing to remove", "  "+c.t.Dim(config.Tilde(dir)+" does not exist"))
		return nil
	}
	if !yes {
		lipgloss.Print(" " + c.t.Warn("? ") + "Remove " + c.t.Bold(config.Tilde(dir)) + " and forget all projects, kits and profiles? " + c.t.Dim("[y/N] "))
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		lipgloss.Println()
		if a := strings.ToLower(strings.TrimSpace(line)); a != "y" && a != "yes" {
			c.result(c.t.Dim("○ ") + "Cancelled. Nothing was removed.")
			return nil
		}
	}
	if err := config.Reset(); err != nil {
		return err
	}
	c.result(c.t.OK("✓ ")+"Removed "+c.t.Bold(config.Tilde(dir)), "  "+c.t.Dim("Next launch starts fresh."))
	return nil
}

// version is the version Go recorded in the binary (the release tag), or "(devel)" if there is none.
func version() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "(devel)"
}
