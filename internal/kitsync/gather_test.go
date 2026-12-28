package kitsync

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/siba-dev/warden/internal/config"
	"github.com/siba-dev/warden/internal/sbx"
)

func TestGather(t *testing.T) {
	w := newWorld()
	f := sbx.Fake{
		Inspected: map[string]sbx.Inspect{"dev-app": {
			Name: "dev-app", Image: "sandbox-kit-assembled:0b93ad1254685ade", Kits: w.refs,
		}},
		TemplateList: append(w.ts,
			sbx.Template{Repository: "docker.io/library/sandbox-kit-assembled", Tag: "0b93ad1254685ade-kit-0", Digest: claudeDigest},
			sbx.Template{Repository: "docker.io/library/sandbox-kit-assembled", Tag: "0b93ad1254685ade-kit-1", Digest: digest("1")},
			sbx.Template{Repository: "docker.io/library/sandbox-kit-assembled", Tag: "0b93ad1254685ade-kit-2", Digest: kitDigest},
		),
		KitImages: map[string]sbx.KitImage{},
	}
	for id, c := range w.current {
		f.KitImages[id] = c.Image
	}
	ctx := context.Background()
	if s := Gather(ctx, f, "dev-app", w.profile); s.State != InSync {
		t.Errorf("in sync = %v %v %s", s.State, s.Changes, s.Reason)
	}
	if s := Gather(ctx, f, "nope", w.profile); s.State != Unknown || !strings.Contains(s.Reason, "sbx inspect") {
		t.Errorf("missing sandbox = %+v", s)
	}
	delete(f.KitImages, toolPath)
	if s := Gather(ctx, f, "dev-app", w.profile); s.State != Unknown || !strings.Contains(s.Reason, toolPath) {
		t.Errorf("failed kit inspect = %+v", s)
	}
	f.Err = errors.New("daemon down")
	if s := Gather(ctx, f, "dev-app", config.Profile{Workload: "sbx/claude"}); s.State != Unknown {
		t.Errorf("sbx failing = %+v", s)
	}
}

func TestGatherLogsTheResult(t *testing.T) {
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })

	w := newWorld()
	f := sbx.Fake{
		Inspected: map[string]sbx.Inspect{"dev-app": {Name: "dev-app", Image: "not-assembled:1", Kits: w.refs}},
		KitImages: map[string]sbx.KitImage{},
	}
	for id, c := range w.current {
		f.KitImages[id] = c.Image
	}
	st := Gather(context.Background(), f, "dev-app", w.profile)
	if st.State != Unknown {
		t.Fatalf("state = %+v", st)
	}
	var line struct {
		Msg, Level, Sandbox, State, Reason string
		Inspect                            sbx.Inspect
		KitInspect                         map[string]struct{ Image string } `json:"kit_inspect"`
	}
	if err := json.Unmarshal(buf.Bytes(), &line); err != nil {
		t.Fatalf("log %q: %v", buf.String(), err)
	}
	if line.Msg != "sync check" || line.Level != "WARN" || line.Sandbox != "dev-app" || line.State != "unknown" ||
		line.Reason != st.Reason || line.Inspect.Image != "not-assembled:1" || line.KitInspect[toolPath].Image == "" {
		t.Errorf("line = %+v", line)
	}
}
