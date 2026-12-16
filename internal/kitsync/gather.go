package kitsync

import (
	"context"
	"sync"

	"github.com/siba-dev/warden/internal/config"
	"github.com/siba-dev/warden/internal/sbx"
)

// Gather asks sbx about sandbox name and profile p and checks them. The `kit inspect` of every
// kit and the `sbx inspect` run at the same time: a registry kit's inspect takes over a second
// (sbx asks the registry), so in a row they add up. `template ls` runs after them, because
// inspecting a local kit may build its image.
func Gather(ctx context.Context, c sbx.Client, name string, p config.Profile) Status {
	ids := append([]string{p.Workload}, p.Mixins...)
	cur := make([]Current, len(ids))
	var ins sbx.Inspect
	var insErr error
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Go(func() {
			img, err := c.KitImage(ctx, id)
			cur[i] = Current{Image: img, Err: err}
		})
	}
	wg.Go(func() { ins, insErr = c.Inspect(ctx, name) })
	wg.Wait()

	in := Input{Profile: &p, Current: map[string]Current{}}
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
