// Tiny trend line for table rows. Gaps (too few isolates) break the line; low-confidence points are hollow.
import { svg } from "../dom.js";
import { formatPercent } from "../format.js";
import { themeColors } from "../theme.js";

const WIDTH = 96, HEIGHT = 26;

/** `spark` is Go's compact form {p: [share per year, -1 = hidden], flags: "o"/"l"/"h" per year}; `years` are shared by all rows. */
export function createSparkline(spark, years, label) {
  const points = years.map((year, i) => ({ year, p: spark.p[i], flag: spark.flags[i] }));
  const root = svg("svg", { class: "sparkline", viewBox: `0 0 ${WIDTH} ${HEIGHT}`, width: WIDTH, height: HEIGHT, role: "img", "aria-label": label });
  root.append(svg("title", null, label));
  const shown = points.filter((p) => p.flag !== "h");
  if (points.length < 2 || shown.length === 0) return root;
  const colors = themeColors();
  const top = Math.max(0.01, ...shown.map((p) => p.p));
  const x = (i) => 3 + (i / (points.length - 1)) * (WIDTH - 6);
  const y = (p) => HEIGHT - 3 - (p / top) * (HEIGHT - 6);
  let d = "", pen = false;
  points.forEach((pt, i) => {
    if (pt.flag === "h") { pen = false; return; }
    d += `${pen ? "L" : "M"}${x(i).toFixed(1)},${y(pt.p).toFixed(1)}`;
    pen = true;
  });
  root.append(svg("path", { d, fill: "none", stroke: colors.primary, "stroke-width": 1.5 }));
  points.forEach((pt, i) => {
    if (pt.flag === "h") return;
    const dot = svg("circle", { cx: x(i), cy: y(pt.p), r: 1.8, fill: pt.flag === "l" ? colors.surface : colors.primary, stroke: colors.primary, "stroke-width": 1.5 });
    dot.append(svg("title", null, `${pt.year}: ${formatPercent(pt.p)}${pt.flag === "l" ? " (low confidence)" : ""}`));
    root.append(dot);
  });
  return root;
}
