package experiments

import "math"

// SampleSizePerArm returns the exposures needed PER ARM to detect a relative
// lift of mde over baseline, at the given confidence and power.
//
// This is the question that should be answered before an experiment starts and
// almost never is. Analyze will report a p-value on any amount of data, so
// without a target there is nothing to stop a reader treating fifty exposures as
// a result. Compare a running experiment's exposures against this number and
// show progress rather than a verdict until it is reached.
//
//	baseline — current conversion rate, e.g. 0.035 for 3.5%
//	mde      — smallest RELATIVE improvement worth detecting, e.g. 0.20 for +20%
//	conf     — confidence level, e.g. 0.95 (matching Analyze)
//	power    — probability of detecting a true effect of that size, e.g. 0.80
//
// The number is often much larger than people expect, and that is the useful
// part: at a 0.35% baseline, detecting a 20% relative lift needs roughly 150k
// exposures per arm, while detecting a doubling needs about 8k. Learning that
// before running an experiment for six weeks is the whole point — a low-traffic
// product usually cannot resolve small effects at all, and is better off
// choosing a higher-frequency metric (clicks rather than purchases) than waiting.
//
// Returns 0 for degenerate inputs (baseline outside (0,1), non-positive mde, or
// a treatment rate that would exceed 1), since no sample size makes those
// answerable.
func SampleSizePerArm(baseline, mde, conf, power float64) int {
	if baseline <= 0 || baseline >= 1 || mde <= 0 {
		return 0
	}
	if conf <= 0 || conf >= 1 || power <= 0 || power >= 1 {
		return 0
	}
	p1 := baseline
	p2 := baseline * (1 + mde)
	if p2 >= 1 {
		return 0 // the improvement would push conversion past 100%
	}

	// Two-sided test, so the confidence level splits across both tails; power is
	// one-sided.
	zAlpha := inverseNormalCDF(1 - (1-conf)/2)
	zBeta := inverseNormalCDF(power)

	diff := p2 - p1
	num := (zAlpha + zBeta) * (zAlpha + zBeta) * (p1*(1-p1) + p2*(1-p2))
	n := num / (diff * diff)
	if math.IsNaN(n) || math.IsInf(n, 0) || n <= 0 {
		return 0
	}
	return int(math.Ceil(n))
}

// SampleSizeTotal is SampleSizePerArm multiplied by the number of arms — the
// total exposures an experiment needs before it can conclude anything.
//
// Worth looking at directly: splitting traffic three ways rather than two does
// not just add 50% to the cost, it also slows every arm's accrual, so a third
// arm is substantially more expensive than it looks. Dropping to two arms is
// often the cheapest way to make an experiment finish.
func SampleSizeTotal(arms int, baseline, mde, conf, power float64) int {
	if arms < 2 {
		return 0
	}
	per := SampleSizePerArm(baseline, mde, conf, power)
	if per == 0 {
		return 0
	}
	return per * arms
}
