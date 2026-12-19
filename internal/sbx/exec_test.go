package sbx

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

// The test binary doubles as a fake `sbx` when WARDEN_FAKE_SBX is set: it answers
// `kit inspect` for a v3 source kit, which sbx v0.55.0 cannot load with --offline.
func TestMain(m *testing.M) {
	if mode := os.Getenv("WARDEN_FAKE_SBX"); mode != "" {
		os.Exit(fakeSbx(mode, os.Args[1:]))
	}
	os.Exit(m.Run())
}

func fakeSbx(mode string, args []string) int {
	if len(args) > 0 && args[0] == "run" { // echo the arguments and a line of stdin; exit 3 on request
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		fmt.Print(strings.Join(args, " ") + " | " + line)
		if mode == "exit3" {
			return 3
		}
		return 0
	}
	if len(args) > 1 && args[1] == "create" { // progress on stderr redrawn with \r, a result on stdout
		fmt.Fprint(os.Stderr, "pulling 10%\rpulling 100%\n")
		fmt.Println("created " + args[3])
		return 0
	}
	offline := strings.Contains(strings.Join(args, " "), "--offline")
	switch {
	case offline:
		fmt.Fprint(os.Stderr, "\n  error: kit ./example-kit is a v3 source kit and this load path has no kit builder configured\n\n")
		return 1
	case mode == "daemon-down":
		fmt.Fprintln(os.Stderr, "error: the sandbox daemon is not running")
		return 1
	}
	fmt.Print(`{"schemaVersion":"3","kind":"mixin","displayName":"Example kit","version":"1.0.0",` +
		`"sandbox":{"image":"sbx-kit-src:example-kit-9eb78e1eae6a"}}`)
	return 0
}

// useFakeSbx puts a copy of the test binary on PATH as sbx.
func useFakeSbx(t *testing.T, mode string) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	name := "sbx"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	b, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), b, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("WARDEN_FAKE_SBX", mode)
}

func TestInspectKitV3(t *testing.T) {
	useFakeSbx(t, "ok")
	k, err := (Exec{}).InspectKit(context.Background(), "./example-kit")
	if err != nil || k.Kind != "mixin" || k.Name != "Example kit" || k.SchemaVersion != "3" {
		t.Errorf("got %+v, %v", k, err)
	}
}

func TestInspectKitDaemonDown(t *testing.T) {
	useFakeSbx(t, "daemon-down")
	_, err := (Exec{}).InspectKit(context.Background(), "./example-kit")
	if err == nil || err.Error() != "the sandbox daemon is not running" {
		t.Errorf("err = %v", err)
	}
}

func TestRunWiresTheTerminal(t *testing.T) {
	useFakeSbx(t, "ok")
	var out bytes.Buffer
	spec := RunSpec{Name: "dev-app", Exists: true, AgentArgs: []string{"--continue"}}
	if err := (Exec{}).Run(context.Background(), spec, strings.NewReader("hello\n"), &out, &out); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "run --name dev-app -- --continue | hello\n" {
		t.Errorf("got %q", got)
	}
}

func TestRunPassesTheExitStatus(t *testing.T) {
	useFakeSbx(t, "exit3")
	err := (Exec{}).Run(context.Background(), RunSpec{Name: "x", Exists: true}, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	var ee *exec.ExitError
	if !errors.As(err, &ee) || ee.ExitCode() != 3 {
		t.Errorf("err = %v", err)
	}
}

func TestRunWithoutSbx(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if err := (Exec{}).Run(context.Background(), RunSpec{Name: "x"}, nil, nil, nil); !errors.Is(err, ErrNotInstalled) {
		t.Errorf("err = %v", err)
	}
}

// syncBuf is a bytes.Buffer two streams can write to at once.
type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func TestLogGetsTheOutputOfCreateButNotJSON(t *testing.T) {
	useFakeSbx(t, "ok")
	var log syncBuf
	ctx := WithLog(context.Background(), &log)
	if err := (Exec{}).Create(ctx, CreateSpec{Name: "dev-app", Workload: "sbx/claude", Project: "/my app"}); err != nil {
		t.Fatal(err)
	}
	if _, err := (Exec{}).KitImage(ctx, "./example-kit"); err != nil {
		t.Fatal(err)
	}
	if _, err := (Exec{}).InspectKit(ctx, "./example-kit"); err != nil { // a query: not logged
		t.Fatal(err)
	}
	// stdout and stderr are separate pipes, so their lines can come in either order.
	got := strings.ReplaceAll(log.String(), "\r\n", "\n")
	for _, want := range []string{
		"$ sbx create --name dev-app sbx/claude \"/my app\"\n",
		"pulling 10%\rpulling 100%\n",
		"created dev-app\n",
	} {
		if !strings.HasPrefix(got, want) && !strings.Contains(got, "\n"+want) {
			t.Errorf("log lacks %q:\n%q", want, got)
		}
	}
	if !strings.HasSuffix(got, "\n$ sbx kit inspect ./example-kit --json\n") { // its JSON on stdout is left out
		t.Errorf("log should end with the kit inspect, without its JSON:\n%q", got)
	}
}

func TestNoLogWithoutWithLog(t *testing.T) {
	useFakeSbx(t, "ok")
	if err := (Exec{}).Create(WithLog(context.Background(), nil), CreateSpec{Name: "x"}); err != nil {
		t.Fatal(err)
	}
}
