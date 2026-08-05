package experiments_test

import (
	"math"
	"testing"

	"github.com/sudarkoff/gnomon/experiments"
)

// The ordinary A/B case must be untouched. Holm on a single comparison is the
// identity, so anyone running two arms sees exactly what they saw before.
func TestHolmIsIdentityForOneTreatment(t *testing.T) {
	control := experiments.Arm{Name: "control", N: 4000, Conversions: 200}
	treatment := experiments.Arm{Name: "treatment", N: 4000, Conversions: 260}

	res := experiments.Analyze(control, []experiments.Arm{treatment}, 0.95)
	if len(res) != 1 {
		t.Fatalf("got %d results, want 1", len(res))
	}
	if res[0].PValueAdj != res[0].PValue {
		t.Errorf("adjusted %g != raw %g for a single comparison", res[0].PValueAdj, res[0].PValue)
	}
	if !res[0].Significant {
		t.Errorf("a clearly significant single comparison was not significant (p=%g)", res[0].PValue)
	}
}

// The bug this fixes: with several arms, each comparison ran at the full alpha,
// so the chance of declaring at least one false winner grew with the arm count.
func TestHolmTightensWithMoreArms(t *testing.T) {
	control := experiments.Arm{Name: "control", N: 2000, Conversions: 100} // 5.0%
	// One arm sits just past the uncorrected 0.05 line on its own.
	marginal := experiments.Arm{Name: "marginal", N: 2000, Conversions: 129}

	alone := findArm(t, experiments.Analyze(control, []experiments.Arm{marginal}, 0.95), "marginal")
	if !alone.Significant {
		t.Fatalf("fixture must be significant on its own to show the correction bites (p=%g)", alone.PValue)
	}

	// Same arm, now one of three comparisons. Its raw p-value has not changed,
	// but it is no longer strong enough to carry a three-way family.
	withOthers := experiments.Analyze(control, []experiments.Arm{
		marginal,
		{Name: "flat_a", N: 2000, Conversions: 101},
		{Name: "flat_b", N: 2000, Conversions: 99},
	}, 0.95)

	m := findArm(t, withOthers, "marginal")
	if m.PValueAdj <= m.PValue {
		t.Errorf("adjusted p (%g) should exceed raw p (%g) with 3 comparisons", m.PValueAdj, m.PValue)
	}
	if m.Significant {
		t.Errorf("a marginal arm stayed significant across 3 comparisons (raw=%g adj=%g)", m.PValue, m.PValueAdj)
	}
}

func TestHolmAdjustedPValuesAreMonotoneAndBounded(t *testing.T) {
	control := experiments.Arm{Name: "control", N: 5000, Conversions: 250}
	res := experiments.Analyze(control, []experiments.Arm{
		{Name: "big", N: 5000, Conversions: 400},
		{Name: "mid", N: 5000, Conversions: 300},
		{Name: "flat", N: 5000, Conversions: 251},
		{Name: "worse", N: 5000, Conversions: 200},
	}, 0.95)

	for _, r := range res {
		if r.PValueAdj < r.PValue-1e-12 {
			t.Errorf("%s: adjusted %g is below raw %g — correction must never loosen", r.Name, r.PValueAdj, r.PValue)
		}
		if r.PValueAdj > 1 || r.PValueAdj < 0 {
			t.Errorf("%s: adjusted p %g outside [0,1]", r.Name, r.PValueAdj)
		}
	}

	// Step-down must preserve ordering: an arm with a smaller raw p-value can
	// never end up with a larger adjusted one.
	for i := range res {
		for j := range res {
			if res[i].PValue < res[j].PValue && res[i].PValueAdj > res[j].PValueAdj+1e-12 {
				t.Errorf("ordering inverted: %s (raw %g, adj %g) vs %s (raw %g, adj %g)",
					res[i].Name, res[i].PValue, res[i].PValueAdj,
					res[j].Name, res[j].PValue, res[j].PValueAdj)
			}
		}
	}
}

// The relative-lift interval is built on the log risk ratio, not as a symmetric
// band around RelLift — the ratio is skewed, so a symmetric interval would be
// wrong on both ends.
func TestRelativeLiftCI(t *testing.T) {
	control := experiments.Arm{Name: "control", N: 4000, Conversions: 200}     // 5.0%
	treatment := experiments.Arm{Name: "treatment", N: 4000, Conversions: 260} // 6.5%

	r := experiments.Analyze(control, []experiments.Arm{treatment}, 0.95)[0]

	if math.Abs(r.RelLift-0.30) > 1e-9 {
		t.Fatalf("RelLift = %g, want 0.30", r.RelLift)
	}
	if !(r.RelCILow < r.RelLift && r.RelLift < r.RelCIHigh) {
		t.Errorf("interval [%g, %g] does not contain RelLift %g", r.RelCILow, r.RelCIHigh, r.RelLift)
	}
	// Known values for these counts: roughly [+8.7%, +55.5%].
	if math.Abs(r.RelCILow-0.087) > 0.01 {
		t.Errorf("RelCILow = %g, want ~0.087", r.RelCILow)
	}
	if math.Abs(r.RelCIHigh-0.555) > 0.01 {
		t.Errorf("RelCIHigh = %g, want ~0.555", r.RelCIHigh)
	}
	// Asymmetry is the point — equal margins would mean we built it wrong.
	lower, upper := r.RelLift-r.RelCILow, r.RelCIHigh-r.RelLift
	if math.Abs(upper-lower) < 1e-6 {
		t.Error("relative CI is symmetric; it should be skewed by the log transform")
	}
}

func TestRelativeLiftCIDegenerate(t *testing.T) {
	control := experiments.Arm{Name: "control", N: 1000, Conversions: 0}
	res := experiments.Analyze(control, []experiments.Arm{
		{Name: "zero_control_ref", N: 1000, Conversions: 50},
	}, 0.95)[0]
	// log(0) is undefined; sanitize collapses it to 0 rather than emitting NaN
	// into JSON.
	if math.IsNaN(res.RelCILow) || math.IsNaN(res.RelCIHigh) {
		t.Error("NaN leaked into the relative CI")
	}

	res = experiments.Analyze(
		experiments.Arm{Name: "control", N: 1000, Conversions: 50},
		[]experiments.Arm{{Name: "zero_treatment", N: 1000, Conversions: 0}}, 0.95)[0]
	if math.IsNaN(res.RelCILow) || math.IsNaN(res.RelCIHigh) {
		t.Error("NaN leaked into the relative CI for a zero-conversion treatment")
	}
}

func findArm(t *testing.T, rs []experiments.Result, name string) experiments.Result {
	t.Helper()
	for _, r := range rs {
		if r.Name == name {
			return r
		}
	}
	t.Fatalf("arm %q not found", name)
	return experiments.Result{}
}
