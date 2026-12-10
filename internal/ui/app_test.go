package ui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/siba-dev/warden/internal/projects"
	"github.com/siba-dev/warden/internal/sbx"
	"github.com/siba-dev/warden/internal/ui/dirpicker"
)

var ctrlC = tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}

func TestCtrlCNeedsTwoPressesOnEveryScreen(t *testing.T) {
	store := &projects.Store{Dirs: []string{"/a"}}
	picker := dirpicker.New(t.TempDir())
	screens := map[string]Model{
		"home":    New(store, sbx.Fake{}),
		"confirm": {store: store, confirm: true},
		"picker":  {store: store, picker: &picker},
	}
	for name, m := range screens {
		first, cmd := m.key(ctrlC)
		// Running cmd would wait out the 2s timer; arming plus a pending timer is what we check.
		if cmd == nil || first.(Model).quitArm == 0 {
			t.Fatalf("%s: first ctrl+c should arm quit and start the disarm timer", name)
		}
		_, cmd = first.(Model).key(ctrlC)
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Errorf("%s: second ctrl+c did not quit", name)
		}
	}
}

func TestCtrlCDisarmsAfterTimeout(t *testing.T) {
	m := New(&projects.Store{}, sbx.Fake{})
	armed, _ := m.key(ctrlC)
	id := armed.(Model).quitArm

	stale, _ := armed.Update(disarmMsg(id + 99)) // an old timer must not disarm
	if stale.(Model).quitArm == 0 {
		t.Error("stale timer disarmed a newer arming")
	}
	done, _ := armed.Update(disarmMsg(id))
	if done.(Model).quitArm != 0 {
		t.Fatal("timer did not disarm")
	}
	again, _ := done.(Model).key(ctrlC) // after the timeout it is a first press again
	if again.(Model).quitArm == 0 {
		t.Error("ctrl+c after the timeout should arm again, not quit")
	}
}

func TestRemoveDialogArrowsAndEnter(t *testing.T) {
	press := func(m Model, k tea.KeyPressMsg) Model { n, _ := m.key(k); return n.(Model) }
	open := func() Model {
		return press(New(&projects.Store{Dirs: []string{"/a", "/b"}}, sbx.Fake{}), tea.KeyPressMsg{Code: 'd'})
	}

	m := open()
	if !m.confirm || m.confirmRemove {
		t.Fatalf("dialog should open on keep: %+v", m)
	}
	if m = press(m, tea.KeyPressMsg{Code: tea.KeyEnter}); m.confirm || len(m.store.Dirs) != 2 {
		t.Errorf("enter on the default must keep: confirm=%v dirs=%v", m.confirm, m.store.Dirs)
	}

	m = press(open(), tea.KeyPressMsg{Code: tea.KeyRight})
	if !m.confirmRemove {
		t.Fatal("right arrow should move focus to remove")
	}
	if m = press(m, tea.KeyPressMsg{Code: tea.KeyLeft}); m.confirmRemove {
		t.Fatal("left arrow should move focus back to keep")
	}
	m = press(press(open(), tea.KeyPressMsg{Code: tea.KeyRight}), tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.confirm || len(m.store.Dirs) != 1 || m.store.Dirs[0] != "/b" {
		t.Errorf("right then enter should remove /a: confirm=%v dirs=%v", m.confirm, m.store.Dirs)
	}
	if m = press(open(), tea.KeyPressMsg{Code: 'y'}); len(m.store.Dirs) != 1 {
		t.Errorf("y should still remove: %v", m.store.Dirs)
	}
}
