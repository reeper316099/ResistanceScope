// SVG building blocks shared by the charts: hatch patterns (low-confidence marks readable without colour).
import { svg } from "../dom.js";

/** A diagonal-stripe pattern in `stripe` colour over `background`. */
export const hatchPattern = (id, stripe, background) =>
  svg("pattern", { id, width: 8, height: 8, patternUnits: "userSpaceOnUse", patternTransform: "rotate(45)" },
    svg("rect", { width: 8, height: 8, fill: background }), svg("line", { x1: 0, y1: 0, x2: 0, y2: 8, stroke: stripe, "stroke-width": 3 }));

let counter = 0;
export const uid = (prefix) => `${prefix}-${++counter}`;

/** Round-number tick values from 0 to at most `max`, about `count` of them. */
export function niceTicks(max, count = 5) {
  const raw = max / count;
  const mag = 10 ** Math.floor(Math.log10(raw));
  const step = [1, 2, 2.5, 5, 10].map((m) => m * mag).find((s) => s >= raw) ?? mag * 10;
  const ticks = [];
  for (let v = 0; v <= max + 1e-9; v += step) ticks.push(Math.round(v * 1e6) / 1e6);
  return { ticks, top: ticks[ticks.length - 1] < max - 1e-9 ? ticks[ticks.length - 1] + step : ticks[ticks.length - 1] };
}
