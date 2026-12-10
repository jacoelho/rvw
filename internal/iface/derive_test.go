package iface_test

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/jacoelho/rvw/internal/iface"
	"github.com/jacoelho/rvw/internal/language"
	"github.com/jacoelho/rvw/internal/source"
)

// fake is an extractor of lang that records the files it is asked about and returns its results.
type fake struct {
	lang  language.ID
	asked *[]string
	out   []iface.Extracted
	not   []iface.NotDerived
	err   error
}

func (f fake) Language() language.ID { return f.lang }

func (f fake) Packages(files []iface.File) []string {
	var out []string
	for _, x := range files {
		out = append(out, f.lang.String()+":"+x.NewPath)
	}
	return out
}

func (f fake) Extract(ctx context.Context, req iface.Request) ([]iface.Extracted, []iface.NotDerived, error) {
	for _, x := range req.Files {
		*f.asked = append(*f.asked, f.lang.String()+":"+x.NewPath)
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	return f.out, f.not, f.err
}

type failingPlacer struct{}

func (failingPlacer) Marks(context.Context, source.Side, string, source.LineRange) (*iface.Marks, error) {
	return nil, errors.New("read facts: boom")
}

// changedSnapshot is the uncommitted change of a repository whose a.go, x.py and notes.txt change.
func changedSnapshot(t *testing.T) *source.Snapshot {
	t.Helper()
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q")
	write("a.go", "package m\n")
	write("x.py", "x = 1\n")
	write("notes.txt", "x\n")
	git("add", "-A")
	git("commit", "-q", "-m", "base")
	write("a.go", "package m\n\nfunc F() {}\n")
	write("x.py", "x = 2\n")
	write("notes.txt", "y\n")
	repo, err := source.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	snap, err := repo.Resolve(t.Context(), slog.New(slog.DiscardHandler), source.Uncommitted())
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

func extractors(t *testing.T, xs ...iface.Extractor) iface.Extractors {
	t.Helper()
	x, err := iface.NewExtractors(xs...)
	if err != nil {
		t.Fatal(err)
	}
	return x
}

// TestDeriveByLanguage covers REQ-API-001: each extractor is asked about the changed files of its
// language alone, in language order, and their changes and packages not derived are joined.
func TestDeriveByLanguage(t *testing.T) {
	t.Parallel()
	snap := changedSnapshot(t)
	var asked []string
	py := fake{lang: language.Python, asked: &asked, not: []iface.NotDerived{{Package: "py", Reason: "r1"}}}
	gx := fake{lang: language.Go, asked: &asked, out: []iface.Extracted{{Package: "m", Name: "F"}}, not: []iface.NotDerived{{Package: "m", Reason: "r2"}}}
	e := extractors(t, py, gx).Eligible(snap)
	if e.Empty() {
		t.Fatal("Eligible is empty; want a.go and x.py")
	}
	derived, not, err := e.Derive(t.Context(), snap.Tree(source.SideOld), snap.Tree(source.SideNew), failingPlacer{})
	if err != nil || len(derived) != 1 || derived[0].Name != "F" {
		t.Fatalf("Derive = %+v, %+v, %v; want F", derived, not, err)
	}
	if want := []string{"go:a.go", "python:x.py"}; !slices.Equal(asked, want) {
		t.Errorf("extractors asked about %q; want %q", asked, want)
	}
	if want := []iface.NotDerived{{Package: "m", Reason: "r2"}, {Package: "py", Reason: "r1"}}; !reflect.DeepEqual(not, want) {
		t.Errorf("not derived = %+v; want %+v", not, want)
	}
}

// TestDerivePlacementFails: a failure to place the changes fails derivation with that error,
// unprefixed, and keeps the packages the extractors could not derive.
func TestDerivePlacementFails(t *testing.T) {
	t.Parallel()
	snap := changedSnapshot(t)
	var asked []string
	gx := fake{lang: language.Go, asked: &asked,
		out: []iface.Extracted{{Package: "m", Name: "F", New: &iface.Site{Path: "a.go", Lines: source.LineRange{Start: 3, End: 3}}}},
		not: []iface.NotDerived{{Package: "m/b", Reason: "type error"}}}
	derived, not, err := extractors(t, gx).Eligible(snap).Derive(t.Context(), snap.Tree(source.SideOld), snap.Tree(source.SideNew), failingPlacer{})
	if err == nil || err.Error() != "read facts: boom" || derived != nil || !reflect.DeepEqual(not, gx.not) {
		t.Errorf("Derive = %+v, %+v, %v; want no change, m/b not derived, and the placer's error", derived, not, err)
	}
}

// TestDeriveCancelled: when ctx ends, Derive returns its error and nothing else.
func TestDeriveCancelled(t *testing.T) {
	t.Parallel()
	snap := changedSnapshot(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var asked []string
	gx := fake{lang: language.Go, asked: &asked, out: []iface.Extracted{{Package: "m", Name: "F"}}}
	derived, not, err := extractors(t, gx).Eligible(snap).Derive(ctx, snap.Tree(source.SideOld), snap.Tree(source.SideNew), failingPlacer{})
	if !errors.Is(err, context.Canceled) || derived != nil || not != nil {
		t.Errorf("Derive = %+v, %+v, %v; want only context.Canceled", derived, not, err)
	}
}

// TestNothingEligible: with no extractor of a changed file's language, nothing is eligible.
func TestNothingEligible(t *testing.T) {
	t.Parallel()
	snap := changedSnapshot(t)
	var asked []string
	if !extractors(t, fake{lang: language.Rust, asked: &asked}).Eligible(snap).Empty() {
		t.Error("Eligible with a Rust extractor is not empty; want empty")
	}
	if !(iface.Extractors{}).Eligible(snap).Empty() {
		t.Error("Eligible of no extractors is not empty; want empty")
	}
}

func TestNewExtractorsRejectsTwoOfOneLanguage(t *testing.T) {
	t.Parallel()
	var asked []string
	if _, err := iface.NewExtractors(fake{lang: language.Go, asked: &asked}, fake{lang: language.Go, asked: &asked}); err == nil {
		t.Error("NewExtractors(go, go) succeeded; want an error")
	}
}
