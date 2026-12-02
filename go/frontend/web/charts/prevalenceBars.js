// Horizontal bar chart of prevalences with 95% confidence whiskers, drawn as SVG. Low-confidence bars are
// hatched and labelled; hidden estimates draw a gray stub with no percentage.
import { LINE_COLORS } from "../colors.js";
import { h, svg } from "../dom.js";
import { describeEstimate, formatCount, isShown } from "../format.js";
import { svgToPngBase64 } from "../svgToPng.js";
import { themeColors } from "../theme.js";
import { hideTooltip, showTooltip } from "../tooltip.js";
import { hatchPattern, uid } from "./shared.js";

const W = 700, LABEL_W = 250, PLOT_X = LABEL_W + 10, PLOT_W = W - PLOT_X - 20, ROW_H = 30, TOP = 8;
const FONT = { "font-family": "sans-serif" };

export function createPrevalenceBars(rows, options) {
  const colors = themeColors();
  const base = LINE_COLORS[0];
  const height = TOP + rows.length * ROW_H + 40;
  const patternId = uid("bars-hatch");
  const root = svg("svg", { viewBox: `0 0 ${W} ${height}`, width: "100%", role: "img", "aria-label": options.ariaLabel, class: "bars-svg" });
  root.append(svg("defs", null, hatchPattern(patternId, base, colors.surface)), svg("rect", { width: W, height, fill: colors.surface }));
  const x = (p) => PLOT_X + (p / 100) * PLOT_W;
  for (const tick of [0, 25, 50, 75, 100]) {
    root.append(svg("line", { x1: x(tick), x2: x(tick), y1: TOP, y2: TOP + rows.length * ROW_H, stroke: colors.border, "stroke-width": 0.6 }),
      svg("text", { x: x(tick), y: TOP + rows.length * ROW_H + 14, "text-anchor": "middle", "font-size": 11, fill: colors.muted, ...FONT }, `${tick}%`));
  }
  root.append(svg("text", { x: PLOT_X + PLOT_W / 2, y: height - 6, "text-anchor": "middle", "font-size": 11, fill: colors.muted, ...FONT }, "% of isolates"));
  const bars = new Map();
  rows.forEach((r, i) => {
    const y = TOP + i * ROW_H, mid = y + ROW_H / 2, e = r.estimate;
    const label = `${r.label} (n=${formatCount(e.n)}${e.flag === "low" ? ", low" : ""})`;
    const g = svg("g", { class: "bar-row", "data-id": r.id, cursor: options.onSelect ? "pointer" : null });
    g.append(svg("text", { x: LABEL_W, y: mid + 4, "text-anchor": "end", "font-size": 12, fill: colors.text, ...FONT }, label));
    let rect;
    if (isShown(e)) {
      rect = svg("rect", { x: x(0), y: y + 5, width: Math.max(1, x(e.p * 100) - x(0)), height: ROW_H - 10, fill: e.flag === "low" ? `url(#${patternId})` : base, stroke: base, "stroke-width": 1 });
      g.append(rect, svg("path", { d: `M${x(e.ci[0] * 100)},${mid}H${x(e.ci[1] * 100)}M${x(e.ci[0] * 100)},${mid - 4}V${mid + 4}M${x(e.ci[1] * 100)},${mid - 4}V${mid + 4}`, stroke: colors.text, "stroke-width": 1.5, fill: "none" }));
    } else {
      rect = svg("rect", { x: x(0), y: y + 5, width: 4, height: ROW_H - 10, fill: colors.nodata });
      g.append(rect);
    }
    bars.set(r.id, { rect, estimate: e, base });
    g.append(svg("rect", { x: 0, y, width: W, height: ROW_H, fill: "transparent" }));
    g.addEventListener("mousemove", (ev) => showTooltip([r.label, describeEstimate(e)], ev.clientX, ev.clientY));
    g.addEventListener("mouseleave", hideTooltip);
    g.addEventListener("click", () => options.onSelect?.(r.id));
    root.append(g);
  });
  const element = h("div", null, h("div", { class: "chart-box chart-bars" }, root),
    h("p", { class: "chart-note" }, "Whiskers show the 95% confidence interval. Hatched bars = low confidence (few isolates). Percentages are shares of sequenced isolates."));
  return {
    element,
    handle: {
      destroy: () => hideTooltip(),
      toPngBase64: () => svgToPngBase64(root, colors.surface),
      highlight: (id) => { for (const [key, b] of bars) if (isShown(b.estimate)) b.rect.setAttribute("fill", key === id ? colors.accent : b.estimate.flag === "low" ? `url(#${patternId})` : b.base); },
    },
  };
}
