// Package logfile is warden's log file, warden.log in a warden folder in the user's cache folder.
// lumberjack rotates it by size. Each line is one JSON object, written with log/slog.
package logfile

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"

	"gopkg.in/natefinch/lumberjack.v2"
)

const (
	maxMB   = 5 // rotate when warden.log passes this size
	backups = 3 // rotated files to keep: warden-<time>.log
)

// Path is where the log file is: warden/warden.log in os.UserCacheDir.
func Path() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "warden", "warden.log"), nil
}

// Open makes slog's default logger write to the log file and logs that warden started. Without
// a cache folder logging is off: log lines never go to the terminal, where they would break the
// TUI and the agent's session. Close the returned closer before exiting.
func Open(version string, args []string) io.Closer {
	path, err := Path()
	if err != nil {
		slog.SetDefault(slog.New(slog.DiscardHandler))
		return io.NopCloser(nil)
	}
	w := New(path)
	slog.SetDefault(slog.New(slog.NewJSONHandler(w, nil)))
	slog.Info("warden started", "version", version, "os", runtime.GOOS, "arch", runtime.GOARCH, "args", args)
	return w
}

// New is the rotating writer for the log file at path. It creates the folder on the first write.
func New(path string) *lumberjack.Logger {
	return &lumberjack.Logger{Filename: path, MaxSize: maxMB, MaxBackups: backups, LocalTime: true}
}
