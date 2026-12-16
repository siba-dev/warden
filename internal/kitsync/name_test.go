package kitsync

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSandboxName(t *testing.T) {
	for _, c := range []struct{ profile, dir, want string }{
		{"Web dev", "/home/me/warden", "web-dev-warden"},
		{"  Python & Go!! ", "/x/My_Project.v2", "python-go-my-project-v2"},
		{"web-dev", filepath.Join("C:", "code", "App"), "web-dev-app"},
		{"日本", "/x/app", ""},
		{"p", "/x/__", ""},
		{strings.Repeat("a", 60), "/x/project", strings.Repeat("a", 60) + "-pr"},
		{strings.Repeat("a", 62), "/x/project", strings.Repeat("a", 62)}, // no trailing hyphen
	} {
		if got := SandboxName(c.profile, c.dir); got != c.want {
			t.Errorf("SandboxName(%q, %q) = %q, want %q", c.profile, c.dir, got, c.want)
		}
	}
}

func TestClashes(t *testing.T) {
	got := Clashes(map[string]string{
		"/a/warden": "web-dev-warden",
		"/b/warden": "web-dev-warden",
		"/c/warden": "web-dev-warden",
		"/a/other":  "web-dev-other",
		"/a/none":   "",
		"/b/none":   "",
	})
	want := map[string][]string{
		"/a/warden": {"/b/warden", "/c/warden"},
		"/b/warden": {"/a/warden", "/c/warden"},
		"/c/warden": {"/a/warden", "/b/warden"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}
