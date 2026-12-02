// Trend chart as one SVG: prevalence per year (lines with 95% confidence bands) above a companion bar chart
// of isolates per year, sharing the x axis. Years with too few isolates are gaps, never zeros.
import { LINE_COLORS } from "../colors.js";
import { h, setStyle, svg } from "../dom.js";
import { describeEstimate, formatCount, isShown } from "../format.js";
import { svgToPngBase64 } from "../svgToPng.js";
import { themeColors } from "../theme.js";
import { hideTooltip, showTooltip } from "../tooltip.js";
import { hatchPattern, niceTicks, uid } from "./shared.js";

const W = 760, AXIS_W = 62, RIGHT = 14, LINE_TOP = 10, LINE_H = 250, BAR_TOP = LINE_TOP + LINE_H + 46, BAR_H = 80, H = BAR_TOP + BAR_H + 30;
const DASHES = [null, "6 3", "2 2", "8 3 2 3", "1 3"];
const FONT = { "font-family": "sans-serif" };

export function createTrendChart(series, options) {
  const colors = themeColors();
  const first = series[0]?.points ?? [];
  const n = first.length;
  const patternId = uid("trend-hatch");
  const root = svg("svg", { viewBox: `0 0 ${W} ${H}`, width: "100%", role: "img", "aria-label": options.ariaLabel, class: "trend-svg" });
  root.append(svg("defs", null, hatchPattern(patternId, colors.primary, colors.surface)), svg("rect", { width: W, height: H, fill: colors.surface }));

  const px = (i) => AXIS_W + (n <= 1 ? (W - AXIS_W - RIGHT) / 2 : (i / (n - 1)) * (W - AXIS_W - RIGHT));
  const maxUpper = Math.max(5, ...series.flatMap((s) => s.points.filter((p) => isShown(p.estimate)).map((p) => p.estimate.ci[1] * 100)));
  const { ticks: yTicks, top: yMax } = niceTicks(Math.min(100, Math.ceil(maxUpper * 1.1)), 5);
  const py = (v) => LINE_TOP + LINE_H - (v / yMax) * LINE_H;

  for (const t of yTicks) {
    root.append(svg("line", { x1: AXIS_W, x2: W - RIGHT, y1: py(t), y2: py(t), stroke: colors.border, "stroke-width": 0.6 }),
      svg("text", { x: AXIS_W - 6, y: py(t) + 4, "text-anchor": "end", "font-size": 11, fill: colors.muted, ...FONT }, `${t}%`));
  }
  root.append(svg("text", { transform: `translate(12, ${LINE_TOP + LINE_H / 2}) rotate(-90)`, "text-anchor": "middle", "font-size": 11, fill: colors.muted, ...FONT }, "% of isolates"));
  const skip = Math.max(1, Math.ceil(n / 12));
  first.forEach((p, i) => { if (i % skip === 0) root.append(svg("text", { x: px(i), y: LINE_TOP + LINE_H + 16, "text-anchor": "middle", "font-size": 11, fill: colors.muted, ...FONT }, String(p.year))); });

  const lineEls = new Map();
  series.forEach((s, si) => {
    const color = LINE_COLORS[si % LINE_COLORS.length];
    const g = svg("g", { class: "trend-series", "data-id": s.id, cursor: "pointer" });
    // Contiguous runs of shown points: one band and one line per run, so gaps are real gaps.
    const runs = [];
    s.points.forEach((p, i) => { if (isShown(p.estimate)) { const last = runs[runs.length - 1]; if (last && last.end === i - 1) { last.pts.push(i); last.end = i; } else runs.push({ pts: [i], end: i }); } });
    for (const run of runs) {
      const upper = run.pts.map((i) => `${px(i).toFixed(1)},${py(s.points[i].estimate.ci[1] * 100).toFixed(1)}`);
      const lower = [...run.pts].reverse().map((i) => `${px(i).toFixed(1)},${py(s.points[i].estimate.ci[0] * 100).toFixed(1)}`);
      if (run.pts.length > 1) g.append(svg("path", { d: `M${upper.join("L")}L${lower.join("L")}Z`, fill: color, "fill-opacity": 0.16, stroke: "none" }));
    }
    const line = svg("path", { d: runs.map((r) => "M" + r.pts.map((i) => `${px(i).toFixed(1)},${py(s.points[i].estimate.p * 100).toFixed(1)}`).join("L")).join(""), fill: "none", stroke: color, "stroke-width": 2, "stroke-dasharray": DASHES[si % DASHES.length], "stroke-linejoin": "round" });
    g.append(line);
    s.points.forEach((p, i) => {
      if (!isShown(p.estimate)) return;
      const cx = px(i), cy = py(p.estimate.p * 100);
      const low = p.estimate.flag === "low";
      const mark = low ? svg("path", { d: `M${cx},${cy - 5}L${cx + 5},${cy + 4}L${cx - 5},${cy + 4}Z`, fill: colors.surface, stroke: color, "stroke-width": 2 })
        : svg("circle", { cx, cy, r: 4, fill: color, stroke: color, "stroke-width": 2 });
      mark.addEventListener("mousemove", (ev) => showTooltip([`Year ${p.year}`, `${s.label}: ${describeEstimate(p.estimate)}`], ev.clientX, ev.clientY));
      mark.addEventListener("mouseleave", hideTooltip);
      g.append(mark);
    });
    g.addEventListener("click", () => options.onSelect?.(s.id));
    root.append(g);
    lineEls.set(s.id, { g, line, color });
  });

  // Companion bars: isolates collected per year.
  const iso = first.map((p) => p.isolates);
  const { ticks: bTicks, top: bMax } = niceTicks(Math.max(4, ...iso), 3);
  const by = (v) => BAR_TOP + BAR_H - (v / bMax) * BAR_H;
  for (const t of bTicks) {
    root.append(svg("line", { x1: AXIS_W, x2: W - RIGHT, y1: by(t), y2: by(t), stroke: colors.border, "stroke-width": 0.6 }),
      svg("text", { x: AXIS_W - 6, y: by(t) + 4, "text-anchor": "end", "font-size": 11, fill: colors.muted, ...FONT }, formatCount(t)));
  }
  root.append(svg("text", { transform: `translate(12, ${BAR_TOP + BAR_H / 2}) rotate(-90)`, "text-anchor": "middle", "font-size": 11, fill: colors.muted, ...FONT }, "Isolates"));
  const bw = Math.max(4, Math.min(40, ((W - AXIS_W - RIGHT) / Math.max(n, 1)) * 0.7));
  first.forEach((p, i) => {
    const ok = p.estimate.flag === "ok", low = p.estimate.flag === "low";
    const bar = svg("rect", { x: px(i) - bw / 2, y: by(p.isolates), width: bw, height: Math.max(0, BAR_TOP + BAR_H - by(p.isolates)), fill: ok ? colors.primary : low ? `url(#${patternId})` : colors.nodata, stroke: ok ? colors.primary : colors.muted, "stroke-width": 1 });
    bar.addEventListener("mousemove", (ev) => showTooltip([`Year ${p.year}`, `${formatCount(p.isolates)} isolates`], ev.clientX, ev.clientY));
    bar.addEventListener("mouseleave", hideTooltip);
    root.append(bar);
  });
  first.forEach((p, i) => { if (i % skip === 0) root.append(svg("text", { x: px(i), y: BAR_TOP + BAR_H + 16, "text-anchor": "middle", "font-size": 11, fill: colors.muted, ...FONT }, String(p.year))); });

  const legend = h("div", { class: "legend-row" });
  series.forEach((s, i) => {
    const swatch = h("span", { class: "legend-swatch" });
    setStyle(swatch, { background: LINE_COLORS[i % LINE_COLORS.length] });
    legend.append(h("button", { class: "legend-chip", type: "button", "data-id": s.id, onclick: () => options.onSelect?.(s.id) }, swatch, s.label));
  });
  const element = h("div", { class: "trend" }, legend, h("div", { class: "chart-box chart-trend" }, root),
    h("p", { class: "chart-note" }, "Lines show prevalence in sequenced isolates with 95% confidence bands. Hollow triangles = low confidence (few isolates that year). Gaps = too few isolates to show. Bars: isolates per year (hatched = low, gray = too few)."));

  return {
    element,
    handle: {
      destroy: () => hideTooltip(),
      toPngBase64: () => svgToPngBase64(root, colors.surface),
      highlight: (id) => {
        for (const [key, e] of lineEls) {
          e.line.setAttribute("stroke-width", key === id ? "4" : "2");
          e.g.setAttribute("opacity", id !== null && id !== key ? "0.3" : "1");
        }
        legend.querySelectorAll("button").forEach((b) => b.classList.toggle("active", b.dataset.id === id));
      },
    },
  };
}
