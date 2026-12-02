package core

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
)

func near(t *testing.T, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 5e-6 {
		t.Errorf("got %f want %f", got, want)
	}
}

func TestWilsonInterval(t *testing.T) {
	// Reference values computed independently with statsmodels proportion_confint(method="wilson").
	for _, c := range []struct {
		k, n   int
		lo, hi float64
	}{
		{0, 10, 0.0, 0.277533}, {1, 10, 0.017876, 0.40415}, {5, 10, 0.236593, 0.763407}, {10, 10, 0.722467, 1.0},
		{50, 100, 0.403832, 0.596168}, {3, 5, 0.230724, 0.882379}, {0, 1, 0.0, 0.793451}, {1, 1, 0.206549, 1.0},
		{12, 40, 0.180748, 0.4543}, {1234, 5678, 0.206796, 0.228247}, {0, 5, 0.0, 0.434482}, {5, 5, 0.565518, 1.0},
	} {
		ci, err := WilsonInterval(c.k, c.n, Z95)
		if err != nil {
			t.Fatal(err)
		}
		near(t, ci[0], c.lo)
		near(t, ci[1], c.hi)
	}
}

func TestWilsonBoundsAndWidth(t *testing.T) {
	if ci, _ := WilsonInterval(0, 7, Z95); ci[0] != 0 {
		t.Error("k=0 must give exactly 0")
	}
	if ci, _ := WilsonInterval(7, 7, Z95); ci[1] != 1 {
		t.Error("k=n must give exactly 1")
	}
	for _, c := range [][2]int{{0, 3}, {1, 3}, {2, 3}, {3, 3}, {499, 1000}, {1, 100000}} {
		ci, _ := WilsonInterval(c[0], c[1], Z95)
		p := float64(c[0]) / float64(c[1])
		if ci[0] < 0 || ci[1] > 1 || ci[0] > p || ci[1] < p {
			t.Errorf("k=%d n=%d interval %v does not contain %f inside [0,1]", c[0], c[1], ci, p)
		}
	}
	width := func(n int) float64 { ci, _ := WilsonInterval(n/2, n, Z95); return ci[1] - ci[0] }
	if !(width(20) > width(200) && width(200) > width(2000)) {
		t.Error("interval should narrow as n grows")
	}
	for _, c := range [][2]int{{1, 0}, {-1, 5}, {6, 5}} {
		if _, err := WilsonInterval(c[0], c[1], Z95); err == nil {
			t.Errorf("k=%d n=%d should be rejected", c[0], c[1])
		}
	}
}

func TestFlagsAtExactThresholds(t *testing.T) {
	for _, c := range []struct {
		n    int
		flag Flag
	}{{0, FlagHidden}, {4, FlagHidden}, {5, FlagLow}, {29, FlagLow}, {30, FlagOK}, {31, FlagOK}, {100000, FlagOK}} {
		if FlagFor(c.n, T) != c.flag {
			t.Errorf("FlagFor(%d)", c.n)
		}
		if e, _ := NewEstimate(0, c.n, T); e.Flag != c.flag {
			t.Errorf("NewEstimate flag for n=%d", c.n)
		}
	}
}

func TestHiddenEstimatesCarryNoPercentage(t *testing.T) {
	e, _ := NewEstimate(3, 4, T)
	if e.Flag != FlagHidden || e.K != 3 || e.N != 4 || e.P != nil || e.CI != nil || e.Shown() {
		t.Errorf("hidden estimate should have no p or ci: %+v", e)
	}
	// And it must not leak a percentage into JSON either (this is what the UI receives).
	s := toJSON(t, e)
	if strings.Contains(s, `"p"`) || strings.Contains(s, `"ci"`) {
		t.Errorf("hidden estimate JSON leaks a number: %s", s)
	}
	s15, _ := NewEstimate(15, 30, T)
	if !s15.Shown() || s15.Pct() != 0.5 || s15.Lo() >= 0.5 {
		t.Errorf("shown estimate wrong: %+v", s15)
	}
	for _, c := range [][2]int{{6, 5}, {-1, 5}} {
		if _, err := NewEstimate(c[0], c[1], T); err == nil {
			t.Errorf("counts %v should be rejected", c)
		}
	}
}

func TestFormatting(t *testing.T) {
	for _, c := range []struct {
		p    float64
		want string
	}{{0, "0%"}, {1, "100%"}, {0.5, "50.0%"}, {0.1234, "12.3%"}, {0.0004, "0.04%"}, {0.9995, "99.95%"}, {0.001, "0.1%"},
		{0.0001, "0.01%"}, {0.00001, "<0.01%"}, {0.99999, ">99.99%"}, {0.99995, ">99.99%"}, {0.9991, "99.91%"}} {
		if got := FormatPercent(c.p); got != c.want {
			t.Errorf("FormatPercent(%v) = %q want %q", c.p, got, c.want)
		}
	}
	if FormatCount(1234567) != "1,234,567" || FormatCount(999) != "999" || FormatCount(0) != "0" || FormatCount(1000) != "1,000" {
		t.Error("FormatCount")
	}
	e50, _ := NewEstimate(50, 100, T)
	e10, _ := NewEstimate(10, 20, T)
	e1, _ := NewEstimate(1, 3, T)
	if got := DescribeEstimate(e50); got != "50.0% (95% CI 40.4%–59.6%), 50 of 100" {
		t.Error(got)
	}
	if !strings.Contains(DescribeEstimate(e10), "low confidence") {
		t.Error("low confidence note")
	}
	if DescribeEstimate(e1) != "Not enough data (n = 3)" {
		t.Error(DescribeEstimate(e1))
	}
}

func TestPercentagePointChange(t *testing.T) {
	mk := func(k, n int) Estimate { e, _ := NewEstimate(k, n, T); return e }
	r := PercentagePointChange(mk(10, 100), mk(50, 100))
	if r.Refused || r.CIOverlap {
		t.Errorf("%+v", r)
	}
	near(t, r.PointsChange, 40)
	if c := PercentagePointChange(mk(48, 100), mk(52, 100)); c.Refused || !c.CIOverlap {
		t.Errorf("close: %+v", c)
	}
	if !PercentagePointChange(mk(1, 4), mk(50, 100)).Refused || !PercentagePointChange(mk(10, 100), mk(5, 29)).Refused {
		t.Error("should refuse hidden or low ends")
	}
	if got := PercentagePointChange(mk(1, 3), mk(50, 100)); !strings.Contains(got.Reason, "n = 3") {
		t.Error(got.Reason)
	}
	a, b := mk(10, 100), mk(60, 100)
	if IntervalsOverlap(a, b) || IntervalsOverlap(b, a) || !IntervalsOverlap(a, a) {
		t.Error("IntervalsOverlap")
	}
}

// The page formats numbers in JavaScript; these vectors are checked here AND in the browser tests so the
// two implementations cannot drift apart.
func TestSharedFormatVectors(t *testing.T) {
	var v struct {
		Percent  [][2]any `json:"percent"`
		Count    [][2]any `json:"count"`
		Estimate []struct {
			Flag Flag        `json:"flag"`
			K    int         `json:"k"`
			N    int         `json:"n"`
			P    *float64    `json:"p"`
			CI   *[2]float64 `json:"ci"`
			Text string      `json:"text"`
		} `json:"estimate"`
	}
	if err := json.Unmarshal(readFixture(t, "format-vectors.json"), &v); err != nil {
		t.Fatal(err)
	}
	for _, c := range v.Percent {
		if got := FormatPercent(c[0].(float64)); got != c[1].(string) {
			t.Errorf("FormatPercent(%v)=%q want %q", c[0], got, c[1])
		}
	}
	for _, c := range v.Count {
		if got := FormatCount(int(c[0].(float64))); got != c[1].(string) {
			t.Errorf("FormatCount(%v)=%q want %q", c[0], got, c[1])
		}
	}
	for _, c := range v.Estimate {
		e := Estimate{Flag: c.Flag, K: c.K, N: c.N, P: c.P, CI: c.CI}
		if got := DescribeEstimate(e); got != c.Text {
			t.Errorf("DescribeEstimate=%q want %q", got, c.Text)
		}
	}
}
