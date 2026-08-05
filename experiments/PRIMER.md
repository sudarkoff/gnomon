# A/B testing primer

For developers who want to run experiments in their app and would rather not
become statisticians. It assumes you can read Go and have never taken a stats
course. Nothing here is a substitute for a textbook — it is the subset that
determines whether your experiment is worth anything.

Read the first two sections before running an experiment. Read the rest when the
numbers start moving.

---

## The one-paragraph version

Show variant A to half your users and variant B to the other half. Count how many
convert in each group. The difference you observe is partly a real effect and
partly luck, and the whole job of this package is telling those apart. Three
numbers matter: **is the split actually even** (if not, stop — nothing else means
anything), **how much data do you need** (usually far more than you expect), and
**how confident can you be in the difference** (less than you would like).

---

## Before you start: can this experiment ever finish?

The most common way to waste a month is to run an experiment that could never have
detected the effect you were looking for. Ask first:

```go
n := experiments.SampleSizePerArm(
    0.035, // baseline: your current conversion rate, 3.5%
    0.20,  // MDE: smallest RELATIVE improvement worth detecting, +20%
    0.95,  // confidence
    0.80,  // power
)
```

**Baseline** is what you convert at today. **MDE** — minimum detectable effect —
is how big an improvement you care about, as a fraction of the baseline. A 20%
MDE on a 3.5% baseline means you want to detect 3.5% → 4.2%.

The answer is often shocking, and that is the point:

| baseline | detect +20% | detect 2× |
|---|---|---|
| 20% | ~1,700/arm | ~80/arm |
| 3.5% | ~11,900/arm | ~630/arm |
| 0.35% | ~122,900/arm | ~6,700/arm |

Two things fall out of that table.

**Rare events are brutally expensive to test.** Halving the baseline roughly
doubles the data you need. If you convert at 0.35% and get 300 visitors a day, an
experiment to detect a 20% lift takes years. It is not that the experiment is
slow — it cannot be run.

**Small effects are much more expensive than big ones.** Detecting a doubling is
cheap. Detecting +20% costs roughly 20× more data than detecting +100%.

If the number is out of reach, do not run the experiment and hope. Change the
question instead: measure something that happens more often. "Did they click the
signup button" happens perhaps 10% of the time; "did they subscribe" perhaps
0.35%. The click is a worse proxy for revenue but a **vastly** cheaper thing to
measure, and a measurable proxy beats an unmeasurable ideal.

Also: every extra arm costs a full arm's worth of traffic *and* slows every other
arm's accrual. `SampleSizeTotal` shows the real bill. Three-way tests are much
more expensive than they look; two arms is usually the right call.

---

## First check: is the experiment even valid?

```go
srm := experiments.SRM(
    []int{4021, 3980},        // exposures actually recorded per arm
    []float64{0.5, 0.5},      // the split you intended
    experiments.DefaultSRMAlpha,
)
if srm.Mismatch {
    // Do not read the results. Fix the assignment bug.
}
```

**SRM** — sample ratio mismatch — asks whether users actually arrived in the
proportions you configured. It is the single most valuable check here, and the
only one that can tell you the experiment is *broken* rather than merely
inconclusive.

Why it matters more than it sounds: `Analyze` only sees the arms you hand it. If
your assignment code silently starves an arm — or never records one at all — the
analysis will still produce a confident lift and a small p-value, computed over a
biased sample. There is no way to detect that from the results themselves. This
is not hypothetical; it is why this function exists.

An SRM failure means the groups are not comparable, so comparing them is
meaningless. It does **not** mean an arm is losing. Throw the data away, fix the
bug, start again.

Note the threshold is 0.001, not the usual 0.05. You check SRM constantly, and at
0.05 one healthy experiment in twenty would be flagged. Real assignment bugs
produce p-values far below 0.001, so the strict threshold loses almost no
sensitivity and makes a flag worth believing.

---

## Reading the results

```go
res := experiments.Analyze(
    experiments.Arm{Name: "control", N: 4000, Conversions: 200},
    []experiments.Arm{{Name: "treatment", N: 4000, Conversions: 260}},
    0.95,
)
```

### p-value

**What it is:** if the two variants were truly identical, the p-value is the
probability of seeing a difference at least this large by luck alone.

**What it is not:** the probability that your variant is better. That is the most
common misreading in the industry, and the number it describes is the "chance to
win" below.

`p = 0.03` means "a difference this big would happen 3% of the time by chance if
there were no real effect". Convention calls below 0.05 "significant", which is
an arbitrary line inherited from agricultural research in the 1920s. Treat 0.04
and 0.06 as the same amount of evidence, because they are.

### Confidence interval

`CILow`/`CIHigh` bound the **absolute** difference in conversion rates;
`RelCILow`/`RelCIHigh` bound the **relative** lift. An absolute
lift of 1.5pp with an interval of [0.2pp, 2.8pp] says: the true effect is
probably positive, but could plausibly be anywhere from barely-there to quite
good.

The interval is usually more useful than the p-value, because it shows *how
uncertain* you are rather than collapsing everything into a yes/no. An interval
spanning zero means you cannot rule out "no effect" — or, importantly, "the new
version is worse".

### Relative vs absolute lift

`AbsLift` is percentage *points* (5% → 6% is +1pp). `RelLift` is the proportional
change (that same move is +20%). Marketing tends to quote relative because it
sounds bigger; both are in `Result` and it is worth being explicit about which
you are showing.

The relative interval is deliberately **not** symmetric around `RelLift`. A ratio
cannot go below −100% but has no ceiling, so the uncertainty is lopsided: a
+30% lift might carry an interval of [+9%, +56%], with more room above than
below. That is correct, not a bug — the interval is built on the log of the
ratio, where the normal approximation actually holds, and then converted back.

### Testing several variants at once

Every comparison you run is another chance to be fooled. Three treatments tested
at 5% each give roughly a **14%** chance that at least one looks like a winner
when nothing is happening.

`Analyze` handles this with a Holm-Bonferroni correction: `PValue` is the raw
result and `PValueAdj` is what `Significant` is actually based on. With a single
treatment the two are identical, so an ordinary A/B test is unaffected — the
correction only bites when you add arms, which is exactly when it should.

The practical consequence is that a third arm is expensive twice over: it costs
another arm's worth of traffic *and* raises the bar every arm must clear. Two
arms whenever you can.

---

## The Bayesian numbers, which are easier to act on

```go
bayes := experiments.AnalyzeBayesian(control, treatments, 0.95)
```

### Chance to win (`ProbBeatControl`)

The probability that the treatment really is better than control. This is the
number people *think* the p-value is, and it answers the question you actually
have. 0.94 means a 94% chance the treatment is genuinely better.

### Expected loss

The average amount of conversion rate you give up if you ship the treatment and
it turns out to be worse. This is the most under-used number in the package,
because it converts a statistical question into a business one.

A treatment with a 90% chance to win and an expected loss of 0.02pp is an easy
ship: probably better, and being wrong costs almost nothing. A treatment with the
same 90% chance but an expected loss of 3pp deserves more data — the downside is
real.

A common rule: ship when expected loss falls below a threshold you set in advance
("I will accept risking 0.1pp"), rather than waiting for significance.

---

## The mistake everyone makes: peeking

If you watch a running experiment and stop as soon as it looks significant, your
false-positive rate is far higher than the 5% you think you signed up for.
Possibly several times higher.

The intuition: random noise wanders. Check once and you have one chance to be
fooled. Check every day for a month and you get thirty chances, and you will stop
on whichever day noise happened to look convincing. Deciding *when* to stop based
on the result you want is how you guarantee finding it.

The fix, cheapest first:

1. **Decide the sample size in advance** (`SampleSizePerArm`) and do not read the
   result until you reach it. Boring, free, effective.
2. **Read but do not act.** Looking is fine; stopping early based on looking is
   not.
3. **Use sequential testing** if you genuinely need to stop early. This package
   does not implement it yet — the maths exists but the honest answer for most
   apps is option 1.

Related: at small sample sizes the numbers swing wildly and look decisive. A
readout at n=50 will happily show 94% chance to win. That is not a result, it is
noise with a confident font.

---

## Practical checklist

Before starting:

- [ ] Pick **one** primary metric. Testing five metrics means five chances at a
      false positive.
- [ ] Compute the sample size. If it is out of reach, pick a more frequent metric
      or do not run the experiment.
- [ ] Write down the MDE and the decision rule now, so you cannot rationalise
      later.
- [ ] Prefer two arms.

While running:

- [ ] Check SRM. If it fails, stop and fix rather than interpret.
- [ ] Do not stop early because it looks good.

When deciding:

- [ ] Look at the confidence interval, not just significance.
- [ ] Check expected loss — is being wrong expensive?
- [ ] "No detectable difference" is a real, useful result. It means stop spending
      effort here.

---

## Things this package deliberately does not do

**Sequential testing.** See peeking above.

**Variance reduction (CUPED and similar).** Techniques that cut required sample
size by using pre-experiment data. Worth having at scale; overkill for most apps.

**Deciding for you.** The package reports numbers. Whether a 0.3pp lift justifies
the maintenance cost of a new code path is a product judgement, and no p-value
will make it for you.
