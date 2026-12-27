//go:build darwin

package main

import (
	"strings"
	"testing"

	"github.com/jacoelho/rvw/internal/source"
)

// TestSeedArgument pins which --seed forms name a seed and which are usage errors.
func TestSeedArgument(t *testing.T) {
	t.Parallel()
	accepted := []struct {
		args []string
		want string
	}{
		{[]string{"last", "--seed", "-"}, "-"},
		{[]string{"last", "--seed", "a.json"}, "a.json"},
		{[]string{"last", "--seed=a.json"}, "a.json"},
		{[]string{"last", "--seed", "./-x"}, "./-x"},
		{[]string{"last", "--seed=-x"}, "-x"},
	}
	for _, tc := range accepted {
		cmd, err := parseArgs(tc.args)
		if err != nil {
			t.Errorf("parseArgs(%q): %v; want seed %q", tc.args, err, tc.want)
			continue
		}
		if cmd.seedPath != tc.want {
			t.Errorf("parseArgs(%q) seed = %q; want %q", tc.args, cmd.seedPath, tc.want)
		}
	}

	rejected := [][]string{
		{"last", "--seed"},
		{"last", "--seed", ""},
		{"last", "--seed="},
		{"last", "--seed", "-x"},
		{"last", "--seed", "--json"},
		{"last", "--seed", "a", "--seed", "b"},
		{"last", "--seed=a", "--seed", "b"},
		{"last", "--seed", "a", "--seed=a"},
	}
	for _, args := range rejected {
		if cmd, err := parseArgs(args); err == nil {
			t.Errorf("parseArgs(%q) = seed %q; want a usage error", args, cmd.seedPath)
		} else if !strings.Contains(err.Error(), "--seed") {
			t.Errorf("parseArgs(%q) error %q does not name --seed", args, err)
		}
	}
}

func TestValidateNeedsSeedAndSourceAndRefusesJSON(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{
		{"validate", "--seed", "s.json", "last"},
		{"validate", "last", "--seed=s.json"},
		{"validate", "branch", "main", "--uncommitted", "--seed", "-"},
	} {
		cmd, err := parseArgs(args)
		if err != nil || cmd.mode != modeValidate || cmd.seedPath == "" {
			t.Errorf("parseArgs(%q) = mode %v, seed %q, %v; want validate with a seed", args, cmd.mode, cmd.seedPath, err)
		}
	}
	if cmd, err := parseArgs([]string{"last", "--seed", "validate"}); err != nil || cmd.mode != modeReview {
		t.Errorf("a seed file named validate made the command validate (%v)", err)
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"validate", "last"}, "--seed"},
		{[]string{"validate", "--seed", "s.json"}, "name a source"},
		{[]string{"validate", "--seed", "s.json", "last", "--json"}, "--json"},
		{[]string{"validate", "--seed", "s.json", "last", "--no-lsp"}, "--no-lsp"},
		{[]string{"last", "validate"}, "unexpected argument"},
	} {
		if _, err := parseArgs(tc.args); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("parseArgs(%q) error %v; want one containing %q", tc.args, err, tc.want)
		}
	}
}

func mustBranch(t *testing.T, ref string, head source.Head) source.Source {
	t.Helper()
	src, err := source.Branch(ref, head)
	if err != nil {
		t.Fatal(err)
	}
	return src
}

// TestBranchBaseRefArgument pins which token after branch is the base ref: the next one unless it
// is absent or one of rvw's options, in which case the base ref is origin/HEAD's target.
func TestBranchBaseRefArgument(t *testing.T) {
	t.Parallel()
	originHead := request{kind: requestOriginHead}
	accepted := []struct {
		args   []string
		want   request
		seed   string
		format format
		noLSP  bool
	}{
		{args: []string{"branch", "--no-lsp"}, want: originHead, noLSP: true},
		{args: []string{"branch"}, want: originHead},
		{args: []string{"branch", "--uncommitted"}, want: request{kind: requestOriginHead, head: source.HeadUncommitted}},
		{args: []string{"branch", "--json"}, want: originHead, format: formatJSON},
		{args: []string{"branch", "--seed", "x"}, want: originHead, seed: "x"},
		{args: []string{"branch", "--seed=x"}, want: originHead, seed: "x"},
		{args: []string{"branch", "refs/heads/--json"}, want: request{exact: mustBranch(t, "refs/heads/--json", source.HeadCommit)}},
		{args: []string{"branch", "-x"}, want: request{exact: mustBranch(t, "-x", source.HeadCommit)}},
		{args: []string{"branch", "--seedling"}, want: request{exact: mustBranch(t, "--seedling", source.HeadCommit)}},
		{args: []string{"--json", "branch"}, want: originHead, format: formatJSON},
		{args: []string{"--json", "branch", "main", "--uncommitted"}, want: request{exact: mustBranch(t, "main", source.HeadUncommitted)}, format: formatJSON},
	}
	for _, tc := range accepted {
		cmd, err := parseArgs(tc.args)
		if err != nil {
			t.Errorf("parseArgs(%q): %v", tc.args, err)
			continue
		}
		if cmd.mode != modeReview || cmd.request != tc.want || cmd.format != tc.format || cmd.seedPath != tc.seed || cmd.noLSP != tc.noLSP {
			t.Errorf("parseArgs(%q) = request %+v, format %v, seed %q, mode %v; want request %+v, format %v, seed %q",
				tc.args, cmd.request, cmd.format, cmd.seedPath, cmd.mode, tc.want, tc.format, tc.seed)
		}
	}

	for _, args := range [][]string{{"branch", "--help"}, {"branch", "-h"}} {
		if cmd, err := parseArgs(args); err != nil || cmd.mode != modeHelp {
			t.Errorf("parseArgs(%q) = mode %v, %v; want help", args, cmd.mode, err)
		}
	}

	rejected := []struct {
		args []string
		want string
	}{
		{[]string{"branch", "main", "extra"}, "unexpected argument"},
		{[]string{"branch", "--uncommitted", "main"}, "unexpected argument"},
		{[]string{"branch", ""}, "base ref"},
	}
	for _, tc := range rejected {
		if cmd, err := parseArgs(tc.args); err == nil {
			t.Errorf("parseArgs(%q) = request %+v; want a usage error", tc.args, cmd.request)
		} else if !strings.Contains(err.Error(), tc.want) {
			t.Errorf("parseArgs(%q) error %q; want it to contain %q", tc.args, err, tc.want)
		}
	}
}
