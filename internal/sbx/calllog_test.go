package sbx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"
)

// captureLog points slog's default logger at a buffer for one test and returns its lines.
func captureLog(t *testing.T) func() []map[string]any {
	t.Helper()
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	return func() []map[string]any {
		var lines []map[string]any
		for _, l := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
			if l == "" {
				continue
			}
			var m map[string]any
			if err := json.Unmarshal([]byte(l), &m); err != nil {
				t.Fatalf("log line %q: %v", l, err)
			}
			lines = append(lines, m)
		}
		return lines
	}
}

func TestLogHasAFailedCallWithItsStderrAndExitCode(t *testing.T) {
	useFakeSbx(t, "daemon-down")
	lines := captureLog(t)
	if _, err := (Exec{}).KitImage(context.Background(), "./example-kit"); err == nil {
		t.Fatal("want an error")
	}
	l := lines()
	if len(l) != 1 {
		t.Fatalf("lines = %v", l)
	}
	got := l[0]
	if got["msg"] != "sbx failed" || got["level"] != "WARN" || got["cmd"] != "kit inspect ./example-kit --json" ||
		got["exit"] != float64(1) || !strings.Contains(got["stderr"].(string), "daemon is not running") {
		t.Errorf("line = %v", got)
	}
}

func TestLogHasASuccessfulCall(t *testing.T) {
	useFakeSbx(t, "ok")
	lines := captureLog(t)
	if _, err := (Exec{}).KitImage(context.Background(), "./example-kit"); err != nil {
		t.Fatal(err)
	}
	l := lines()
	if len(l) != 1 || l[0]["msg"] != "sbx" || l[0]["cmd"] != "kit inspect ./example-kit --json" || l[0]["duration"] == "" {
		t.Errorf("lines = %v", l)
	}
}

func TestLogLeavesOutRepeatedListResults(t *testing.T) {
	lines := captureLog(t)
	lastList.err = ""
	ctx, ls := context.Background(), []string{"ls", "--json"}
	down := errors.New("the sandbox daemon is not running")
	logCall(ctx, ls, time.Millisecond, nil, nil, "")  // ok, as before: left out
	logCall(ctx, ls, time.Millisecond, down, nil, "") // fails: logged
	logCall(ctx, ls, time.Millisecond, down, nil, "") // the same failure: left out
	logCall(ctx, ls, time.Millisecond, nil, nil, "")  // back: logged
	logCall(ctx, ls, time.Millisecond, nil, nil, "")  // ok again: left out
	l := lines()
	if len(l) != 2 || l[0]["msg"] != "sbx failed" || l[1]["msg"] != "sbx" {
		t.Errorf("lines = %v", l)
	}
}
