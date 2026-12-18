package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseRun(t *testing.T) {
	for _, c := range []struct {
		args []string
		want runArgs
	}{
		{nil, runArgs{}},
		{[]string{"~/code/app"}, runArgs{target: "~/code/app"}},
		{[]string{"-p", "Web dev", "app"}, runArgs{target: "app", profile: "Web dev"}},
		{[]string{"app", "--profile", "Dev"}, runArgs{target: "app", profile: "Dev"}},
		{[]string{"--profile=Dev", "."}, runArgs{target: ".", profile: "Dev"}},
		{[]string{"-p=Dev"}, runArgs{profile: "Dev"}},
		{[]string{".", "--", "--continue", "-p", "x"}, runArgs{target: ".", agent: []string{"--continue", "-p", "x"}}},
		{[]string{"--help"}, runArgs{help: true}},
	} {
		got, err := parseRun(c.args)
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: got %+v, %v", c.args, got, err)
		}
	}
}

func TestParseRunRefusals(t *testing.T) {
	for args, want := range map[string]string{
		"-p":     "-p needs a profile name",
		"a b":    "takes one directory or project",
		"-x app": "unknown flag -x",
	} {
		if _, err := parseRun(strings.Fields(args)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: err = %v", args, err)
		}
	}
}
