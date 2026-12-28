package sbx

import (
	"context"
	"errors"
	"log/slog"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// This file writes every sbx call to slog's default logger, which main points at the log file
// (internal/logfile). A call that succeeds is one line with its command and duration, plus
// stderr if it printed any. A call that fails also carries the exit code, the error, the whole
// stderr and the stdout. The `ls` of the 5-second refresh is left out when it succeeds, and when
// it fails with the same error as the last time, so a stopped daemon is one line, not one every 5 seconds.

var lastList struct {
	sync.Mutex
	err string
}

// logCall logs one call of `sbx ARGS...` that ran for d.
func logCall(ctx context.Context, args []string, d time.Duration, err error, stdout []byte, stderr string) {
	cmd := strings.Join(args, " ")
	attrs := []any{"cmd", cmd, "duration", d.Round(time.Millisecond).String()}
	if len(args) > 0 && args[0] == "ls" && !logListChange(err) {
		return
	}
	if err == nil {
		if s := strings.TrimSpace(stderr); s != "" {
			attrs = append(attrs, "stderr", s)
		}
		slog.Info("sbx", attrs...)
		return
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		attrs = append(attrs, "exit", exit.ExitCode())
	}
	if ctx.Err() != nil {
		attrs = append(attrs, "canceled", ctx.Err().Error())
	}
	attrs = append(attrs, "error", err.Error(), "stderr", stderr, "stdout", string(stdout))
	slog.Warn("sbx failed", attrs...)
}

// logListChange reports whether an `ls` that ended with err is worth a line: a failure with
// another error than the last `ls`, or the first success after a failure.
func logListChange(err error) bool {
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	lastList.Lock()
	defer lastList.Unlock()
	changed := msg != lastList.err
	lastList.err = msg
	return changed
}
