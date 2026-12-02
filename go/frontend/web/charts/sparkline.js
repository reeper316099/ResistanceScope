// Tiny trend line for table rows. Gaps (too few isolates) break the line; low-confidence points are hollow.
import { svg } from "../dom.js";
import { describeEstimate, isShown } from "../format.js";
import { themeColors } from "../theme.js";

const WIDTH = 96, HEIGHT = 26;

export function createSparkline(points, label) {
  const root = svg("svg", { class: "sparkline", viewBox: `0 0 ${WIDTH} ${HEIGHT}`, width: WIDTH, height: HEIGHT, role: "img", "aria-label": label });
  root.append(svg("title", null, label));
  const shown = points.filter((p) => isShown(p.estimate));
  if (points.length < 2 || shown.length === 0) return root;
  const colors = themeColors();
  const top = Math.max(0.01, ...shown.map((p) => p.estimate.p));
  const x = (i) => 3 + (i / (points.length - 1)) * (WIDTH - 6);
  const y = (p) => HEIGHT - 3 - (p / top) * (HEIGHT - 6);
  let d = "", pen = false;
  points.forEach((pt, i) => {
    if (!isShown(pt.estimate)) { pen = false; return; }
    d += `${pen ? "L" : "M"}${x(i).toFixed(1)},${y(pt.estimate.p).toFixed(1)}`;
    pen = true;
  });
  root.append(svg("path", { d, fill: "none", stroke: colors.primary, "stroke-width": 1.5 }));
  points.forEach((pt, i) => {
    if (!isShown(pt.estimate)) return;
    const dot = svg("circle", { cx: x(i), cy: y(pt.estimate.p), r: 1.8, fill: pt.estimate.flag === "low" ? colors.surface : colors.primary, stroke: colors.primary, "stroke-width": 1.5 });
    dot.append(svg("title", null, `${pt.year}: ${describeEstimate(pt.estimate)}`));
    root.append(dot);
  });
  return root;
}
