package server

import (
	"testing"

	"github.com/jacoelho/rvw/internal/arrangement"
	"github.com/jacoelho/rvw/internal/iface"
	"github.com/jacoelho/rvw/internal/language/go/packages"
	"github.com/jacoelho/rvw/internal/review"
	"github.com/jacoelho/rvw/internal/reviewapi"
)

func TestDomainValuesHaveTheirWireValue(t *testing.T) {
	t.Parallel()
	pairs := [][2]string{
		{string(review.Human), string(reviewapi.Human)},
		{string(review.Agent), string(reviewapi.Agent)},
		{string(review.Old), string(reviewapi.Old)},
		{string(review.New), string(reviewapi.New)},
		{string(review.TargetReview), string(reviewapi.TargetReview)},
		{string(review.TargetFile), string(reviewapi.TargetFile)},
		{string(review.TargetLine), string(reviewapi.TargetLine)},
		{string(review.TargetRange), string(reviewapi.TargetRange)},
		{string(iface.Added), string(reviewapi.InterfaceAdded)},
		{string(iface.Removed), string(reviewapi.InterfaceRemoved)},
		{string(iface.Modified), string(reviewapi.InterfaceModified)},
		{string(iface.ImpactBreaking), string(reviewapi.ImpactBreaking)},
		{string(iface.ImpactAdditive), string(reviewapi.ImpactAdditive)},
		{string(iface.ImpactCompatible), string(reviewapi.ImpactCompatible)},
		{string(iface.VerdictBreaking), string(reviewapi.VerdictBreaking)},
		{string(iface.VerdictCompatible), string(reviewapi.VerdictCompatible)},
		{string(iface.ScopeDirectory), string(reviewapi.NotDerivedDirectory)},
		{string(iface.ScopePackage), string(reviewapi.NotDerivedPackage)},
		{string(iface.ScopeSummary), string(reviewapi.NotDerivedSummary)},
		{string(iface.StateNone), string(reviewapi.DerivationNone)},
		{string(iface.StateRunning), string(reviewapi.DerivationRunning)},
		{string(iface.StateExcluded), string(reviewapi.DerivationExcluded)},
		{string(iface.StateComplete), string(reviewapi.DerivationComplete)},
		{string(iface.StatePartial), string(reviewapi.DerivationPartial)},
		{string(iface.StateUnavailable), string(reviewapi.DerivationUnavailable)},
		{string(iface.StateFailed), string(reviewapi.DerivationFailed)},
		{string(iface.FilterAll), string(reviewapi.FilterAll)},
		{string(iface.FilterBreaking), string(reviewapi.FilterBreaking)},
		{string(iface.FilterAgent), string(reviewapi.FilterAgent)},
		{string(iface.FilterUnchecked), string(reviewapi.FilterUnchecked)},
		{string(iface.FilterExcluded), string(reviewapi.FilterExcluded)},
		{string(iface.FilterMatches), string(reviewapi.FilterMatches)},
		{string(iface.RowDerived), string(reviewapi.RowDerived)},
		{string(iface.RowDiagnostic), string(reviewapi.RowDiagnostic)},
		{string(iface.RowAgent), string(reviewapi.RowAgent)},
		{string(iface.RowMatch), string(reviewapi.RowMatch)},
		{string(iface.RowUnchecked), string(reviewapi.RowUnchecked)},
		{string(iface.RowExcluded), string(reviewapi.RowExcluded)},
		{string(packages.Added), string(reviewapi.PackageAdded)},
		{string(packages.Removed), string(reviewapi.PackageRemoved)},
		{string(packages.Changed), string(reviewapi.PackageChanged)},
		{string(arrangement.KindStep), string(reviewapi.ArrangementStep)},
		{string(arrangement.KindOther), string(reviewapi.ArrangementOther)},
		{string(arrangement.KindDir), string(reviewapi.ArrangementDir)},
		{string(arrangement.KindVendored), string(reviewapi.ArrangementVendored)},
		{string(arrangement.KindGenerated), string(reviewapi.ArrangementGenerated)},
		{string(arrangement.KindRound), string(reviewapi.ArrangementRound)},
		{string(arrangement.KindFile), string(reviewapi.ArrangementFile)},
	}
	for _, p := range pairs {
		if p[0] != p[1] {
			t.Errorf("domain value %q is %q on the wire", p[0], p[1])
		}
	}
}
