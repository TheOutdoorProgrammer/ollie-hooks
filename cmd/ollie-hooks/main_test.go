package main

import (
	"testing"

	"github.com/TheOutdoorProgrammer/ollie-hooks/hook"
)

func TestHostArg(t *testing.T) {
	cases := []struct {
		args []string
		host hook.Host
		ok   bool
	}{
		{nil, hook.HostClaude, true},
		{[]string{"claude"}, hook.HostClaude, true},
		{[]string{"codex"}, hook.HostCodex, true},
		{[]string{"nope"}, "", false},
		{[]string{"codex", "extra"}, "", false},
	}
	for _, tc := range cases {
		host, ok := hostArg(tc.args)
		if host != tc.host || ok != tc.ok {
			t.Errorf("hostArg(%v) = %q,%v; want %q,%v", tc.args, host, ok, tc.host, tc.ok)
		}
	}
}

func TestWiringArgs(t *testing.T) {
	host, check, ok := wiringArgs([]string{"codex", "--check"})
	if !ok || host != hook.HostCodex || !check {
		t.Errorf("codex check args = %q,%v,%v", host, check, ok)
	}
	if _, _, ok := wiringArgs([]string{"bogus"}); ok {
		t.Error("unknown wiring argument must fail")
	}
}
