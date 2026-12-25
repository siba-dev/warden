package main

import (
	"github.com/siba-dev/warden/internal/config"
	"os"
	"strings"
	"testing"
)

func TestHelpFlags(t *testing.T) {
	home := t.TempDir()
	for _, k := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(k, home)
	}
	dir, _ := config.ConfigDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	c := newCLI()
	for _, args := range [][]string{{"-h"}, {"--help"}, {"help"}, {"reset", "--help"}, {"reset", "-h"}} {
		if err := run(c, args); err != nil {
			t.Errorf("%v: %v", args, err)
		}
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatal("`reset --help` must show help, not reset the config")
	}
}

func TestUnknownArgumentsPointToHelp(t *testing.T) {
	err := run(newCLI(), []string{"bogus"})
	if err == nil || !strings.Contains(err.Error(), "warden --help") {
		t.Errorf("err = %v", err)
	}
}

func TestVersion(t *testing.T) {
	for _, args := range [][]string{{"--version"}, {"version"}} {
		if err := run(newCLI(), args); err != nil {
			t.Errorf("%v: %v", args, err)
		}
	}
	if err := run(newCLI(), []string{"version", "extra"}); err == nil {
		t.Error("version with extra arguments must fail")
	}
}
