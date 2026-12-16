package interfaces_test

import (
	"strings"
	"testing"

	"github.com/jacoelho/rvw/internal/iface"
	"github.com/jacoelho/rvw/internal/language/go/interfaces"
)

func TestPromotedFieldEvidence(t *testing.T) {
	needGo(t)
	const hosts = `package p
type Config struct{ options }
type Also struct{ *middle }
type middle struct{ options }
type Shadow struct{ options; Value bool }
type Ambiguous struct{ options; other }
type other struct{ Value bool }
`
	const prefix = "package p\ntype options struct {\n"
	const suffix = "\n}\n"
	tree := func(field string) memTree {
		return memTree{"go.mod": goMod, "config.go": hosts, "options.go": prefix + field + suffix}
	}
	for _, tc := range []struct {
		name, before, after string
		verdict, ambiguous  iface.Verdict
	}{
		{"change", "Value int", "Value string", iface.VerdictBreaking, ""},
		{"loss", "Value int", "", iface.VerdictBreaking, iface.VerdictCompatible},
		{"gain", "", "Value int", iface.VerdictCompatible, iface.VerdictBreaking},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, not := extract(t, interfaces.Extractor{}, iface.MaxTreeBytes, tree(tc.before), tree(tc.after))
			if len(not) != 0 {
				t.Fatalf("unchecked: %+v", not)
			}
			want := map[string]int{"Config": 2, "Also": 3}
			if tc.ambiguous != "" {
				want["Ambiguous"] = 6
			}
			for _, e := range got {
				verdict := tc.verdict
				if e.Name == "Ambiguous" {
					verdict = tc.ambiguous
				}
				line, ok := want[e.Name]
				if !ok || e.Status != iface.Modified || e.Verdict != verdict || e.Old == nil || e.New == nil ||
					e.Old.Path != "config.go" || e.New.Path != "config.go" || e.Old.Lines.Start != line || e.New.Lines.Start != line ||
					!strings.Contains(strings.Join(e.Messages, " "), e.Name+".Value") {
					t.Errorf("want affected host at config.go:%d, got %+v", line, e)
				}
				delete(want, e.Name)
				if e.Name == "Ambiguous" {
					if e.OldCause != nil || e.NewCause != nil || !strings.Contains(strings.Join(e.Messages, " "), "cause unresolved") {
						t.Errorf("ambiguous selector must not link to a member: %+v", e)
					}
					continue
				}
				for i, cause := range []*iface.Site{e.OldCause, e.NewCause} {
					present := []string{tc.before, tc.after}[i] != ""
					if present != (cause != nil) || cause != nil && (cause.Path != "options.go" || cause.Lines.Start != 3) {
						t.Errorf("wrong side or location of cause %d for %s: %+v", i, e.Name, cause)
					}
				}
			}
			if len(want) > 0 {
				t.Errorf("missing host changes: %v", want)
			}
		})
	}
}
