package experiments_test

import (
	"testing"

	"github.com/sudarkoff/gnomon/experiments"
)

// Textbook case, so a numerics regression cannot hide: baseline 20%, detecting a
// 10% relative lift (20% -> 22%) at 95%/80% needs ~6,500 per arm.
func TestSampleSizeKnownCase(t *testing.T) {
	n := experiments.SampleSizePerArm(0.20, 0.10, 0.95, 0.80)
	if n < 6400 || n > 6600 {
		t.Errorf("n = %d, want ~6500 per arm", n)
	}
}

// The case that motivated this: a very low baseline makes small effects
// unreachable, and the numbers should say so loudly enough that nobody starts
// the experiment.
func TestSampleSizeAtLowBaseline(t *testing.T) {
	const baseline = 0.0035 // 0.35% signup rate

	doubling := experiments.SampleSizePerArm(baseline, 1.0, 0.95, 0.80)
	if doubling < 6000 || doubling > 7500 {
		t.Errorf("doubling: n = %d, want ~6700 per arm", doubling)
	}

	modest := experiments.SampleSizePerArm(baseline, 0.20, 0.95, 0.80)
	if modest < 100000 {
		t.Errorf("+20%%: n = %d, want >100k per arm — the point is that it is out of reach", modest)
	}
	if modest <= doubling {
		t.Error("detecting a smaller effect must need a larger sample")
	}
}

func TestSampleSizeMonotonicity(t *testing.T) {
	// Smaller effects, higher confidence and higher power all cost more data.
	base := experiments.SampleSizePerArm(0.10, 0.20, 0.95, 0.80)

	if smaller := experiments.SampleSizePerArm(0.10, 0.10, 0.95, 0.80); smaller <= base {
		t.Errorf("halving the MDE did not increase n (%d vs %d)", smaller, base)
	}
	if stricter := experiments.SampleSizePerArm(0.10, 0.20, 0.99, 0.80); stricter <= base {
		t.Errorf("raising confidence did not increase n (%d vs %d)", stricter, base)
	}
	if powered := experiments.SampleSizePerArm(0.10, 0.20, 0.95, 0.90); powered <= base {
		t.Errorf("raising power did not increase n (%d vs %d)", powered, base)
	}
}

func TestSampleSizeDegenerateInputs(t *testing.T) {
	cases := map[string]int{
		"zero baseline":     experiments.SampleSizePerArm(0, 0.2, 0.95, 0.80),
		"baseline of 1":     experiments.SampleSizePerArm(1, 0.2, 0.95, 0.80),
		"negative baseline": experiments.SampleSizePerArm(-0.1, 0.2, 0.95, 0.80),
		"zero mde":          experiments.SampleSizePerArm(0.2, 0, 0.95, 0.80),
		"negative mde":      experiments.SampleSizePerArm(0.2, -0.5, 0.95, 0.80),
		"lift exceeds 100%": experiments.SampleSizePerArm(0.6, 1.0, 0.95, 0.80), // 60% -> 120%
		"conf out of range": experiments.SampleSizePerArm(0.2, 0.2, 1.5, 0.80),
		"power of 1":        experiments.SampleSizePerArm(0.2, 0.2, 0.95, 1.0),
	}
	for name, n := range cases {
		if n != 0 {
			t.Errorf("%s: n = %d, want 0", name, n)
		}
	}
}

func TestSampleSizeTotalScalesWithArms(t *testing.T) {
	per := experiments.SampleSizePerArm(0.10, 0.20, 0.95, 0.80)

	if two := experiments.SampleSizeTotal(2, 0.10, 0.20, 0.95, 0.80); two != per*2 {
		t.Errorf("2 arms: total = %d, want %d", two, per*2)
	}
	// The reason to look at the total: a third arm costs another full arm's
	// worth of traffic AND slows every arm's accrual.
	if three := experiments.SampleSizeTotal(3, 0.10, 0.20, 0.95, 0.80); three != per*3 {
		t.Errorf("3 arms: total = %d, want %d", three, per*3)
	}
	if one := experiments.SampleSizeTotal(1, 0.10, 0.20, 0.95, 0.80); one != 0 {
		t.Errorf("1 arm: total = %d, want 0 — there is nothing to compare", one)
	}
	if bad := experiments.SampleSizeTotal(3, 0, 0.20, 0.95, 0.80); bad != 0 {
		t.Errorf("degenerate baseline: total = %d, want 0", bad)
	}
}
