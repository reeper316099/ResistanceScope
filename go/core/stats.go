package core

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Z95 is the 95% two-sided normal quantile (the z in the Wilson formula).
const Z95 = 1.959963984540054

// Flag is the confidence bucket of an estimate.
type Flag string

// The three confidence buckets.
const (
	FlagHidden Flag = "hidden"
	FlagLow    Flag = "low"
	FlagOK     Flag = "ok"
)

// Estimate is a proportion with its sample size. Hidden estimates deliberately carry NO percentage
// (P and CI are nil), so a noisy number cannot be shown by accident.
type Estimate struct {
	Flag Flag        `json:"flag"`
	K    int         `json:"k"`
	N    int         `json:"n"`
	P    *float64    `json:"p,omitempty"`
	CI   *[2]float64 `json:"ci,omitempty"`
}

// Shown reports whether the estimate has a percentage that may be displayed.
func (e Estimate) Shown() bool { return e.Flag != FlagHidden }

// Pct returns the proportion; only call it when Shown() is true.
func (e Estimate) Pct() float64 {
	if e.P == nil {
		panic("core: Pct called on a hidden estimate")
	}
	return *e.P
}

// Lo and Hi return the confidence bounds; only call them when Shown() is true.
func (e Estimate) Lo() float64 { return e.CI[0] }
func (e Estimate) Hi() float64 { return e.CI[1] }

// WilsonInterval is the Wilson score interval for k of n.
func WilsonInterval(k, n int, z float64) ([2]float64, error) {
	if n <= 0 || k < 0 || k > n {
		return [2]float64{}, fmt.Errorf("Wilson interval needs integers with 0 <= k <= n and n > 0 (got k=%d, n=%d)", k, n)
	}
	fk, fn := float64(k), float64(n)
	p := fk / fn
	z2 := z * z
	denom := 1 + z2/fn
	centre := (p + z2/(2*fn)) / denom
	half := (z * math.Sqrt(p*(1-p)/fn+z2/(4*fn*fn))) / denom
	lo := math.Max(0, centre-half)
	if k == 0 {
		lo = 0
	}
	hi := math.Min(1, centre+half)
	if k == n {
		hi = 1
	}
	return [2]float64{lo, hi}, nil
}

// FlagFor returns hidden (n < MinCellN), low (n < LowConfidenceN) or ok.
func FlagFor(n int, t Thresholds) Flag {
	if n < t.MinCellN {
		return FlagHidden
	}
	if n < t.LowConfidenceN {
		return FlagLow
	}
	return FlagOK
}

// NewEstimate builds an Estimate for k of n isolates, applying the hide / low-confidence thresholds.
func NewEstimate(k, n int, t Thresholds) (Estimate, error) {
	if k < 0 || n < 0 || k > n {
		return Estimate{}, fmt.Errorf("invalid counts: k=%d, n=%d", k, n)
	}
	flag := FlagFor(n, t)
	if flag == FlagHidden {
		return Estimate{Flag: flag, K: k, N: n}, nil
	}
	ci, err := WilsonInterval(k, n, Z95)
	if err != nil {
		return Estimate{}, err
	}
	p := float64(k) / float64(n)
	return Estimate{Flag: flag, K: k, N: n, P: &p, CI: &ci}, nil
}

// est is NewEstimate for counts that were already validated; a violation is a programming or data bug.
func est(k, n int, t Thresholds) Estimate {
	e, err := NewEstimate(k, n, t)
	if err != nil {
		panic("core: " + err.Error())
	}
	return e
}

// IntervalsOverlap is true if the two intervals overlap, so a difference is not clearly real.
func IntervalsOverlap(a, b Estimate) bool {
	return a.CI[0] <= b.CI[1] && b.CI[0] <= a.CI[1]
}

// FormatCount formats a whole number with thousands separators.
func FormatCount(v int) string {
	s := strconv.Itoa(v)
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

// FormatPercent formats a proportion (0..1) as a percentage; never rounds a non-zero value to 0%.
func FormatPercent(p float64) string {
	if p <= 0 {
		return "0%"
	}
	if p >= 1 {
		return "100%"
	}
	pct := p * 100
	switch {
	case pct < 0.01:
		return "<0.01%"
	case pct < 0.1:
		return fmt.Sprintf("%.2f%%", pct)
	case pct > 99.99:
		return ">99.99%"
	case pct > 99.9:
		return fmt.Sprintf("%.2f%%", pct)
	}
	return fmt.Sprintf("%.1f%%", pct)
}

// FormatKofN formats "k of n" with thousands separators.
func FormatKofN(e Estimate) string { return FormatCount(e.K) + " of " + FormatCount(e.N) }

// DescribeEstimate is one line for an estimate, or a not-enough-data note.
func DescribeEstimate(e Estimate) string {
	if !e.Shown() {
		return "Not enough data (n = " + FormatCount(e.N) + ")"
	}
	base := fmt.Sprintf("%s (95%% CI %s–%s), %s", FormatPercent(e.Pct()), FormatPercent(e.Lo()), FormatPercent(e.Hi()), FormatKofN(e))
	if e.Flag == FlagLow {
		return base + ", low confidence"
	}
	return base
}

// TrendChange is the result of comparing two time points: a number, or an explanation of why we refuse.
type TrendChange struct {
	Refused      bool
	Reason       string
	PointsChange float64
	CIOverlap    bool
}

// PercentagePointChange refuses unless BOTH ends rest on enough isolates (flag ok).
func PercentagePointChange(from, to Estimate) TrendChange {
	if from.Flag != FlagOK || to.Flag != FlagOK {
		thin := from
		if from.Flag == FlagOK {
			thin = to
		}
		return TrendChange{
			Refused: true,
			Reason:  fmt.Sprintf("Not enough isolates to compare (n = %s; at least the low-confidence threshold is needed at both ends).", FormatCount(thin.N)),
		}
	}
	return TrendChange{PointsChange: (to.Pct() - from.Pct()) * 100, CIOverlap: IntervalsOverlap(from, to)}
}
