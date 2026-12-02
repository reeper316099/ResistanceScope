// World choropleth drawn as SVG from the country outlines Go sends. Countries with too few isolates are
// hatched gray (never coloured), low-confidence countries are coloured AND hatched, and the legend is part of
// the SVG so exported PNGs keep it.
import { api } from "../api.js";
import { PREVALENCE_BINS, SEQUENTIAL_COLORS, binIndex, prevalenceColor } from "../colors.js";
import { h, svg } from "../dom.js";
import { describeEstimate, formatCount, formatPercent, isShown } from "../format.js";
import { svgToPngBase64 } from "../svgToPng.js";
import { themeColors } from "../theme.js";
import { hideTooltip, showTooltip } from "../tooltip.js";

const MAP_HEIGHT = 480, LEGEND_HEIGHT = 74, WIDTH = 960;
const COUNT_EDGES = [5, 30, 100, 1000, 10000];
const COUNT_BINS = [
  { color: SEQUENTIAL_COLORS[1], label: "5–29" }, { color: SEQUENTIAL_COLORS[2], label: "30–99" }, { color: SEQUENTIAL_COLORS[3], label: "100–999" },
  { color: SEQUENTIAL_COLORS[4], label: "1,000–9,999" }, { color: SEQUENTIAL_COLORS[5], label: "≥10,000" },
];
const countColor = (n) => { const i = binIndex(n, COUNT_EDGES); return i < 0 ? null : COUNT_BINS[i].color; };
const FONT = { "font-family": "sans-serif" };

let geometry = null;
/** The projected map is fetched from Go once and kept. */
const loadGeometry = () => (geometry ??= api.worldMap().catch((e) => { geometry = null; throw e; }));

/** Creates the map; call update(mode, data) to draw it. Resolves once the outlines are loaded. */
export async function createWorldMap(options) {
  const world = await loadGeometry();
  const colors = themeColors();
  const root = svg("svg", { viewBox: `0 0 ${WIDTH} ${MAP_HEIGHT + LEGEND_HEIGHT}`, width: "100%", role: "img", "aria-label": options.ariaLabel, class: "map-svg" });
  const defs = svg("defs", null,
    svg("pattern", { id: "rs-hatch-gray", width: 6, height: 6, patternUnits: "userSpaceOnUse", patternTransform: "rotate(45)" },
      svg("rect", { width: 6, height: 6, fill: colors.surface2 }), svg("line", { x1: 0, y1: 0, x2: 0, y2: 6, stroke: colors.nodata, "stroke-width": 2.2 })),
    svg("pattern", { id: "rs-hatch-low", width: 7, height: 7, patternUnits: "userSpaceOnUse", patternTransform: "rotate(45)" },
      svg("line", { x1: 0, y1: 0, x2: 0, y2: 7, stroke: "#ffffff", "stroke-opacity": 0.6, "stroke-width": 1.6 }),
      svg("line", { x1: 3.5, y1: 0, x2: 3.5, y2: 7, stroke: "#000000", "stroke-opacity": 0.4, "stroke-width": 1.6 })));
  const land = svg("g"), overlays = svg("g", { "pointer-events": "none" }), legendGroup = svg("g");
  root.append(defs, svg("rect", { width: WIDTH, height: MAP_HEIGHT + LEGEND_HEIGHT, fill: colors.surface }),
    svg("path", { d: world.ocean, fill: colors.surface2, stroke: colors.border, "stroke-width": 1 }), land, overlays, legendGroup);

  const shapes = [];
  const drawn = new Set();
  for (const c of world.countries) {
    if (c.iso3) drawn.add(c.iso3);
    const path = svg("path", { d: c.d, fill: colors.surface2, stroke: colors.border, "stroke-width": 0.5, "fill-rule": "evenodd", "data-iso": c.iso3 });
    const overlay = svg("path", { d: c.d, fill: "none", "stroke-width": 0, "fill-rule": "evenodd" });
    land.append(path);
    overlays.append(overlay);
    shapes.push({ iso3: c.iso3 || null, name: c.name, path, overlay });
  }

  const tableHost = h("div");
  const element = h("div", { class: "map-wrap" }, root, h("details", { class: "table-fallback" }, h("summary", null, "Show as a table (keyboard and screen-reader friendly)"), tableHost));
  let mode = "count", byIso = new Map(), selected = null, lastData = [];
  const nameOf = (iso, fallback) => byIso.get(iso)?.name ?? fallback;

  const describe = (datum, name) => {
    if (!datum || datum.n === 0) return [name, "No isolates with this country in the data"];
    const flagText = datum.flag === "hidden" ? `Fewer than ${options.thresholds.minCellN} isolates: not shown`
      : datum.flag === "low" ? `Low confidence (fewer than ${options.thresholds.lowConfidenceN} isolates)` : "";
    if (mode === "prevalence" && datum.estimate) return [name, describeEstimate(datum.estimate)];
    return [name, `${formatCount(datum.n)} isolates`, flagText].filter((l) => l !== "");
  };

  const paint = () => {
    for (const s of shapes) {
      const datum = s.iso3 ? byIso.get(s.iso3) : undefined;
      let fill = colors.surface2, overlay = "none";
      if (datum && datum.n > 0) {
        if (datum.flag === "hidden") fill = "url(#rs-hatch-gray)";
        else {
          const c = mode === "prevalence" && datum.estimate ? prevalenceColor(datum.estimate) : countColor(datum.n);
          fill = c ?? "url(#rs-hatch-gray)";
          if (datum.flag === "low") overlay = "url(#rs-hatch-low)";
        }
      }
      s.path.setAttribute("fill", fill);
      s.overlay.setAttribute("fill", overlay);
      const isSel = selected !== null && s.iso3 === selected;
      s.path.setAttribute("stroke", isSel ? colors.accent : colors.border);
      s.path.setAttribute("stroke-width", isSel ? "2.2" : "0.5");
      if (isSel) land.append(s.path); // draw the outline on top of its neighbours
    }
  };
  for (const s of shapes) {
    s.path.addEventListener("mousemove", (ev) => showTooltip(describe(s.iso3 ? byIso.get(s.iso3) : undefined, nameOf(s.iso3, s.name)), ev.clientX, ev.clientY));
    s.path.addEventListener("mouseleave", hideTooltip);
    s.path.addEventListener("click", () => { if (s.iso3 && (byIso.get(s.iso3)?.n ?? 0) > 0) options.onSelect(s.iso3 === selected ? null : s.iso3); });
  }

  const drawLegend = () => {
    legendGroup.replaceChildren();
    const y0 = MAP_HEIGHT + 8;
    const bins = mode === "count" ? COUNT_BINS : PREVALENCE_BINS;
    legendGroup.append(svg("text", { x: 8, y: y0 + 10, "font-size": 12, "font-weight": 600, fill: colors.text, ...FONT }, mode === "count" ? "Isolates per country" : "% of isolates with the gene"));
    let x = 8;
    for (const bin of bins) {
      legendGroup.append(svg("rect", { x, y: y0 + 18, width: 22, height: 13, fill: bin.color, stroke: colors.border, "stroke-width": 0.5 }),
        svg("text", { x: x + 27, y: y0 + 29, "font-size": 11, fill: colors.text, ...FONT }, bin.label));
      x += 40 + bin.label.length * 6.2;
    }
    let sx = 8;
    for (const item of [
      { label: `Fewer than ${options.thresholds.minCellN} isolates: not shown`, fill: "url(#rs-hatch-gray)" },
      { label: `Low confidence (<${options.thresholds.lowConfidenceN} isolates): hatched`, fill: "#31688e", overlay: "url(#rs-hatch-low)" },
      { label: "No isolates", fill: colors.surface2 },
    ]) {
      legendGroup.append(svg("rect", { x: sx, y: y0 + 42, width: 22, height: 13, fill: item.fill, stroke: colors.border, "stroke-width": 0.5 }));
      if (item.overlay) legendGroup.append(svg("rect", { x: sx, y: y0 + 42, width: 22, height: 13, fill: item.overlay }));
      legendGroup.append(svg("text", { x: sx + 27, y: y0 + 53, "font-size": 11, fill: colors.text, ...FONT }, item.label));
      sx += 52 + item.label.length * 5.6;
    }
  };

  const drawTable = (data) => {
    const rows = [...data].sort((a, b) => b.n - a.n);
    tableHost.replaceChildren(h("table", { class: "data-table" },
      h("caption", null, mode === "count" ? "Isolates per country" : "Prevalence per country"),
      h("thead", null, h("tr", null, h("th", { scope: "col" }, "Country"), h("th", { scope: "col", class: "num" }, "Isolates (n)"),
        mode === "prevalence" ? h("th", { scope: "col" }, "Share with the gene") : null, h("th", { scope: "col" }, "Confidence"))),
      h("tbody", null, ...rows.map((d) => h("tr", { class: d.iso3 === selected ? "selected" : "" },
        h("th", { scope: "row" }, h("button", { class: "link-button", type: "button", onclick: () => options.onSelect(d.iso3 === selected ? null : d.iso3) }, d.name)),
        h("td", { class: "num" }, formatCount(d.n)),
        mode === "prevalence" ? h("td", null, d.estimate && isShown(d.estimate) ? `${formatPercent(d.estimate.p)} (${formatPercent(d.estimate.ci[0])}–${formatPercent(d.estimate.ci[1])})` : "not shown") : null,
        h("td", null, d.flag === "hidden" ? "too few isolates" : d.flag === "low" ? "low" : "ok"))))));
  };

  return {
    element,
    update(nextMode, data) {
      mode = nextMode; lastData = data; byIso = new Map(data.map((d) => [d.iso3, d]));
      paint(); drawLegend(); drawTable(data);
    },
    setSelected(iso) { selected = iso; paint(); drawTable(lastData); },
    toPngBase64: () => svgToPngBase64(root, colors.surface),
    destroy: () => hideTooltip(),
  };
}
