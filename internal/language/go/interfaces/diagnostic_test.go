package interfaces

import (
	"testing"

	"golang.org/x/tools/go/packages"
)

func TestToolDiagnostic(t *testing.T) {
	t.Parallel()
	const output = "\n  \r\n  unknown flag  \nusage"
	if got := firstLine(output); got != "unknown flag" {
		t.Errorf("first actionable line = %q", got)
	}
	if got := loadError(packages.Error{Msg: output}); got != "unknown flag" {
		t.Errorf("package load diagnostic = %q", got)
	}
	if got := loadError(packages.Error{Msg: "\n\t "}); got == "" {
		t.Fatal("blank tool output left the unchecked package without a reason")
	}
}
