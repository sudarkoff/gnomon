package experiments

import "math"

// SRMResult reports whether the observed traffic split matches the intended one.
type SRMResult struct {
	Observed  []int     `json:"observed"`   // exposures actually recorded per arm
	Expected  []float64 `json:"expected"`   // exposures the weights predict, given the same total
	ChiSquare float64   `json:"chi_square"` // goodness-of-fit statistic
	PValue    float64   `json:"p_value"`    // P(a split this uneven | assignment is working)
	Mismatch  bool      `json:"mismatch"`   // PValue < alpha — treat the experiment as invalid
}

// DefaultSRMAlpha is the conventional threshold for calling a sample ratio
// mismatch. It is far stricter than the 0.05 used for experiment results, and
// deliberately so: an SRM check runs on every page load, and at 0.05 one healthy
// experiment in twenty would be flagged. A real assignment bug produces p-values
// many orders of magnitude below this, so the strict threshold costs almost no
// sensitivity while making a flag worth believing.
const DefaultSRMAlpha = 0.001

// SRM tests whether observed exposures per arm match the intended split.
//
// This is the cheapest, highest-value check in the package, and the only one
// that can tell you the experiment is broken rather than merely inconclusive.
// Analyze and AnalyzeBayesian see only the arms they are handed: if assignment
// silently starves an arm, or drops one entirely, they will still produce a
// confident-looking lift and p-value computed over a biased sample. That is not
// a hypothetical failure — an experiment ran for six weeks with a variation
// receiving 0% of a configured 33% share, and no amount of downstream analysis
// could have revealed it.
//
// observed is exposures per arm; weights is the intended split, in the same
// order. weights need not sum to 1 — they are normalised — so the raw values
// from a feature-flag definition can be passed straight in. alpha is the
// significance threshold; pass DefaultSRMAlpha unless you have a reason not to.
//
// A mismatch invalidates the experiment. It does not mean one arm is losing; it
// means the arms are not comparable, so the comparison is meaningless until the
// assignment bug is fixed. Discard the data rather than reading it.
//
// Degenerate inputs (fewer than two arms, mismatched lengths, no exposures, or
// non-positive weights) return Mismatch false with a PValue of 1: "no evidence
// of a problem", which is the safe answer when there is nothing to test.
func SRM(observed []int, weights []float64, alpha float64) SRMResult {
	res := SRMResult{Observed: observed, PValue: 1}
	if len(observed) < 2 || len(observed) != len(weights) {
		return res
	}

	total := 0
	for _, o := range observed {
		if o < 0 {
			return res
		}
		total += o
	}
	weightSum := 0.0
	for _, w := range weights {
		if w <= 0 {
			return res // a zero-weight arm has no expectation to compare against
		}
		weightSum += w
	}
	if total == 0 || weightSum <= 0 {
		return res
	}

	// Expected counts under the intended split, scaled to the observed total, so
	// the test asks "is this split uneven?" and not "did we get the traffic we
	// forecast?" — the latter is not a bug.
	expected := make([]float64, len(weights))
	chi := 0.0
	for i, w := range weights {
		expected[i] = float64(total) * (w / weightSum)
		d := float64(observed[i]) - expected[i]
		chi += (d * d) / expected[i]
	}

	res.Expected = expected
	res.ChiSquare = chi
	res.PValue = finiteOr(chiSquareSurvival(chi, len(observed)-1), 1)
	res.Mismatch = res.PValue < alpha
	return res
}

// chiSquareSurvival returns P(X > x) for a chi-square distribution with df
// degrees of freedom — the probability of a split at least this uneven when
// assignment is working correctly.
//
// Equals the regularized upper incomplete gamma Q(df/2, x/2). Implemented with
// the standard series/continued-fraction split (series converges quickly below
// a+1, the continued fraction above it) so the package stays dependency-free,
// matching the hand-rolled inverseNormalCDF already here.
func chiSquareSurvival(x float64, df int) float64 {
	if df <= 0 || math.IsNaN(x) {
		return 1
	}
	if x <= 0 {
		return 1
	}
	return gammaQ(float64(df)/2, x/2)
}

// gammaQ is the regularized upper incomplete gamma function Q(a, x) = 1 - P(a, x).
func gammaQ(a, x float64) float64 {
	if x < 0 || a <= 0 {
		return 1
	}
	if x < a+1 {
		return 1 - gammaSeries(a, x)
	}
	return gammaContinuedFraction(a, x)
}

// gammaSeries evaluates the lower regularized incomplete gamma P(a, x) by its
// series expansion. Converges fast for x < a+1.
func gammaSeries(a, x float64) float64 {
	const (
		maxIter = 500
		eps     = 3e-14
	)
	if x <= 0 {
		return 0
	}
	ap := a
	sum := 1 / a
	del := sum
	for range maxIter {
		ap++
		del *= x / ap
		sum += del
		if math.Abs(del) < math.Abs(sum)*eps {
			break
		}
	}
	return sum * math.Exp(-x+a*math.Log(x)-lgamma(a))
}

// gammaContinuedFraction evaluates the upper regularized incomplete gamma
// Q(a, x) by its continued fraction (modified Lentz). Converges fast for
// x >= a+1.
func gammaContinuedFraction(a, x float64) float64 {
	const (
		maxIter = 500
		eps     = 3e-14
		tiny    = 1e-300
	)
	b := x + 1 - a
	c := 1 / tiny
	d := 1 / b
	h := d
	for i := 1; i <= maxIter; i++ {
		an := -float64(i) * (float64(i) - a)
		b += 2
		d = an*d + b
		if math.Abs(d) < tiny {
			d = tiny
		}
		c = b + an/c
		if math.Abs(c) < tiny {
			c = tiny
		}
		d = 1 / d
		del := d * c
		h *= del
		if math.Abs(del-1) < eps {
			break
		}
	}
	return math.Exp(-x+a*math.Log(x)-lgamma(a)) * h
}

func lgamma(x float64) float64 {
	v, _ := math.Lgamma(x)
	return v
}
