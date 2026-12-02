// Number formatting for the page. These mirror core/stats.go (FormatCount, FormatPercent, DescribeEstimate);
// a shared set of test vectors (core/testdata/format-vectors.json) is checked against BOTH implementations.
const integerFormat = new Intl.NumberFormat("en-US");

export function formatCount(value) {
  return integerFormat.format(value);
}

export function formatPercent(p) {
  if (p <= 0) return "0%";
  if (p >= 1) return "100%";
  const pct = p * 100;
  if (pct < 0.01) return "<0.01%";
  if (pct < 0.1) return `${pct.toFixed(2)}%`;
  if (pct > 99.99) return ">99.99%";
  if (pct > 99.9) return `${pct.toFixed(2)}%`;
  return `${pct.toFixed(1)}%`;
}

/** An estimate from Go has p and ci unless it is hidden. */
export const isShown = (e) => e.flag !== "hidden";

export function describeEstimate(e) {
  if (!isShown(e)) return `Not enough data (n = ${formatCount(e.n)})`;
  const base = `${formatPercent(e.p)} (95% CI ${formatPercent(e.ci[0])}–${formatPercent(e.ci[1])}), ${formatCount(e.k)} of ${formatCount(e.n)}`;
  return e.flag === "low" ? `${base}, low confidence` : base;
}
