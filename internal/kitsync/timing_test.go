package kitsync

import (
	"context"
	"os"
	"sort"
	"testing"
	"time"

	"github.com/siba-dev/warden/internal/config"
	"github.com/siba-dev/warden/internal/sbx"
)

// TestTiming times every step of a sync check against the real sbx one after another, twice
// (the second round shows what is cached), then times Gather, which warden runs and which
// does the slow steps at the same time. It reads the profile from your
// warden config.json and changes nothing. Skipped unless both variables are set:
//
//	WARDEN_SBX_SANDBOX=dev-warden WARDEN_PROFILE=dev go test -run TestTiming -v ./internal/kitsync
func TestTiming(t *testing.T) {
	name, prof := os.Getenv("WARDEN_SBX_SANDBOX"), os.Getenv("WARDEN_PROFILE")
	if name == "" || prof == "" {
		t.Skip("set WARDEN_SBX_SANDBOX and WARDEN_PROFILE to time a check against the real sbx")
	}
	store, err := config.Open()
	if err != nil {
		t.Fatal(err)
	}
	p, ok := store.Profile(prof)
	if !ok {
		t.Fatalf("no profile %q", prof)
	}
	ctx, c := context.Background(), sbx.Exec{}

	type step struct {
		what string
		took time.Duration
	}
	for round := 1; round <= 2; round++ {
		var steps []step
		timed := func(what string, f func()) {
			start := time.Now()
			f()
			steps = append(steps, step{what, time.Since(start)})
		}
		total := time.Now()

		timed("sbx ls", func() {
			if _, err := c.List(ctx); err != nil {
				t.Errorf("sbx ls: %v", err)
			}
		})
		in := Input{Profile: &p, Current: map[string]Current{}}
		for _, id := range append([]string{p.Workload}, p.Mixins...) {
			timed("sbx kit inspect "+id, func() {
				img, err := c.KitImage(ctx, id)
				in.Current[id] = Current{Image: img, Err: err}
			})
		}
		var ins sbx.Inspect
		timed("sbx inspect "+name, func() {
			if ins, err = c.Inspect(ctx, name); err != nil {
				t.Errorf("sbx inspect: %v", err)
			}
		})
		timed("sbx template ls", func() {
			if in.Templates, err = c.Templates(ctx); err != nil {
				t.Errorf("sbx template ls: %v", err)
			}
		})
		var st Status
		timed("trace and compare (no sbx)", func() {
			in.Refs = ins.Kits
			in.Applied, in.AppliedErr = sbx.AppliedKits(ins, in.Templates)
			st = Check(in)
		})
		all := time.Since(total)

		t.Logf("round %d: %v in all, status %v %v %s", round, all.Round(time.Millisecond), st.State, st.Changes, st.Reason)
		sort.SliceStable(steps, func(i, j int) bool { return steps[i].took > steps[j].took })
		for _, s := range steps {
			t.Logf("  %8v  %3.0f%%  %s", s.took.Round(time.Millisecond), 100*s.took.Seconds()/all.Seconds(), s.what)
		}
	}
	for round := 1; round <= 2; round++ {
		start := time.Now()
		st := Gather(ctx, c, name, p)
		t.Logf("Gather, as warden runs it, round %d: %v, status %v %v %s", round, time.Since(start).Round(time.Millisecond), st.State, st.Changes, st.Reason)
	}
}
