package experiments_test

import (
	"math"
	"testing"

	"github.com/sudarkoff/gnomon/experiments"
)

func TestSRMHealthySplit(t *testing.T) {
	// A 50/50 split that landed almost exactly even. Nothing to report.
	res := experiments.SRM([]int{5012, 4988}, []float64{0.5, 0.5}, experiments.DefaultSRMAlpha)
	if res.Mismatch {
		t.Errorf("healthy split flagged as mismatch (p=%g, chi2=%g)", res.PValue, res.ChiSquare)
	}
	if res.PValue < 0.5 {
		t.Errorf("p-value = %g, want a large value for an even split", res.PValue)
	}
}

// The regression case: an experiment configured as a three-way even split ran
// for six weeks with the control arm receiving nothing at all. Analyze could not
// see this — it only compares the arms it is handed — so the bug survived until
// someone queried the table by hand. SRM must make it unmissable.
func TestSRMCatchesAStarvedArm(t *testing.T) {
	observed := []int{0, 622, 532} // control never recorded
	weights := []float64{0.33, 0.34, 0.33}

	res := experiments.SRM(observed, weights, experiments.DefaultSRMAlpha)
	if !res.Mismatch {
		t.Fatalf("a completely missing arm was not flagged (p=%g, chi2=%g)", res.PValue, res.ChiSquare)
	}
	if res.PValue > 1e-50 {
		t.Errorf("p-value = %g; a missing arm should be astronomically improbable", res.PValue)
	}
	if len(res.Expected) != 3 || res.Expected[0] < 300 {
		t.Errorf("expected counts = %v; control should have expected ~380", res.Expected)
	}
}

// Known chi-square value, so a numerics regression cannot hide behind a
// plausible-looking p-value: observed 60/40 against an even split gives
// chi2 = 4.0 on 1 degree of freedom, for which P(X > 4) = 0.0455.
func TestSRMKnownChiSquare(t *testing.T) {
	res := experiments.SRM([]int{60, 40}, []float64{0.5, 0.5}, experiments.DefaultSRMAlpha)
	if math.Abs(res.ChiSquare-4.0) > 1e-9 {
		t.Errorf("chi2 = %g, want 4.0", res.ChiSquare)
	}
	if math.Abs(res.PValue-0.0455) > 5e-4 {
		t.Errorf("p-value = %g, want ~0.0455", res.PValue)
	}
	// Notably NOT a mismatch at the default alpha: a 60/40 split on 100 users is
	// ordinary noise, and flagging it would make the check worthless.
	if res.Mismatch {
		t.Error("60/40 on n=100 should not trip the default alpha")
	}
}

func TestSRMNormalisesWeights(t *testing.T) {
	// Weights straight out of a feature-flag definition need not sum to 1.
	unnormalised := experiments.SRM([]int{300, 700}, []float64{3, 7}, experiments.DefaultSRMAlpha)
	normalised := experiments.SRM([]int{300, 700}, []float64{0.3, 0.7}, experiments.DefaultSRMAlpha)

	if math.Abs(unnormalised.ChiSquare-normalised.ChiSquare) > 1e-9 {
		t.Errorf("chi2 differed by weight scale: %g vs %g", unnormalised.ChiSquare, normalised.ChiSquare)
	}
	if unnormalised.Mismatch {
		t.Error("a split matching its weights was flagged")
	}
}

func TestSRMUnevenIntendedSplit(t *testing.T) {
	// 90/10 is a legitimate design (a cautious rollout), not a mismatch.
	res := experiments.SRM([]int{9000, 1000}, []float64{0.9, 0.1}, experiments.DefaultSRMAlpha)
	if res.Mismatch {
		t.Errorf("an intended 90/10 split was flagged (p=%g)", res.PValue)
	}
	// But the same counts against an intended even split certainly are.
	res = experiments.SRM([]int{9000, 1000}, []float64{0.5, 0.5}, experiments.DefaultSRMAlpha)
	if !res.Mismatch {
		t.Error("9000/1000 against an intended 50/50 was not flagged")
	}
}

func TestSRMDegenerateInputsAreSafe(t *testing.T) {
	// "No evidence of a problem" is the safe answer when there is nothing to
	// test. Reporting a mismatch here would cry wolf on every new experiment.
	cases := map[string]experiments.SRMResult{
		"single arm":       experiments.SRM([]int{100}, []float64{1}, experiments.DefaultSRMAlpha),
		"length mismatch":  experiments.SRM([]int{50, 50}, []float64{0.5}, experiments.DefaultSRMAlpha),
		"no exposures yet": experiments.SRM([]int{0, 0}, []float64{0.5, 0.5}, experiments.DefaultSRMAlpha),
		"zero-weight arm":  experiments.SRM([]int{50, 50}, []float64{1, 0}, experiments.DefaultSRMAlpha),
		"negative count":   experiments.SRM([]int{-1, 50}, []float64{0.5, 0.5}, experiments.DefaultSRMAlpha),
		"negative weight":  experiments.SRM([]int{50, 50}, []float64{0.5, -0.5}, experiments.DefaultSRMAlpha),
		"empty":            experiments.SRM(nil, nil, experiments.DefaultSRMAlpha),
	}
	for name, res := range cases {
		if res.Mismatch {
			t.Errorf("%s: reported a mismatch on degenerate input", name)
		}
		if res.PValue != 1 {
			t.Errorf("%s: p-value = %g, want 1", name, res.PValue)
		}
	}
}

func TestSRMAllFieldsFinite(t *testing.T) {
	for _, obs := range [][]int{{1, 1}, {1, 1000000}, {0, 1}, {500, 500}} {
		res := experiments.SRM(obs, []float64{0.5, 0.5}, experiments.DefaultSRMAlpha)
		if math.IsNaN(res.ChiSquare) || math.IsInf(res.ChiSquare, 0) {
			t.Errorf("observed %v: chi2 not finite (%g)", obs, res.ChiSquare)
		}
		if math.IsNaN(res.PValue) || res.PValue < 0 || res.PValue > 1 {
			t.Errorf("observed %v: p-value out of range (%g)", obs, res.PValue)
		}
	}
}
