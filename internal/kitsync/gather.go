package kitsync

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/siba-dev/warden/internal/config"
	"github.com/siba-dev/warden/internal/sbx"
)

// Gather asks sbx about sandbox name and profile p and checks them. The `kit inspect` of every
// kit and the `sbx inspect` run at the same time: a registry kit's inspect takes over a second
// (sbx asks the registry), so in a row they add up. `template ls` runs after them, because
// inspecting a local kit may build its image. The result goes to the log (logResult).
func Gather(ctx context.Context, c sbx.Client, name string, p config.Profile) (st Status) {
	start := time.Now()
	ids := append([]string{p.Workload}, p.Mixins...)
	cur := make([]Current, len(ids))
	var ins sbx.Inspect
	var insErr error
	in := Input{Profile: &p, Current: map[string]Current{}}
	defer func() { logResult(name, p, st, time.Since(start), ins, in) }()

	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Go(func() {
			img, err := c.KitImage(ctx, id)
			cur[i] = Current{Image: img, Err: err}
		})
	}
	wg.Go(func() { ins, insErr = c.Inspect(ctx, name) })
	wg.Wait()

	for i, id := range ids {
		in.Current[id] = cur[i]
	}
	if insErr != nil {
		return Status{State: Unknown, Reason: "sbx inspect: " + insErr.Error()}
	}
	var err error
	if in.Templates, err = c.Templates(ctx); err != nil {
		return Status{State: Unknown, Reason: "sbx template ls: " + err.Error()}
	}
	in.Refs = ins.Kits
	in.Applied, in.AppliedErr = sbx.AppliedKits(ins, in.Templates)
	return Check(in)
}

// logResult logs a sync check. An unknown result also carries everything the check compared
// (the parts of `sbx inspect`, `template ls` and every `kit inspect` that warden reads), so the
// cause can be found from the log alone.
func logResult(name string, p config.Profile, st Status, d time.Duration, ins sbx.Inspect, in Input) {
	attrs := []any{"sandbox", name, "profile", p.Name, "state", st.State.String(), "duration", d.Round(time.Millisecond).String()}
	if len(st.Changes) > 0 {
		ch := make([]string, len(st.Changes))
		for i, c := range st.Changes {
			ch[i] = c.String()
		}
		attrs = append(attrs, "changes", ch)
	}
	if st.State != Unknown {
		slog.Info("sync check", attrs...)
		return
	}
	type kit struct {
		Image  string `json:"image,omitempty"`
		Digest string `json:"digest,omitempty"`
		Error  string `json:"error,omitempty"`
	}
	kits := map[string]kit{}
	for id, c := range in.Current {
		k := kit{Image: c.Image.Image, Digest: c.Image.Digest}
		if c.Err != nil {
			k.Error = c.Err.Error()
		}
		kits[id] = k
	}
	attrs = append(attrs, "reason", st.Reason, "workload", p.Workload, "mixins", p.Mixins,
		"inspect", ins, "kit_inspect", kits, "templates", in.Templates)
	slog.Warn("sync check", attrs...)
}
