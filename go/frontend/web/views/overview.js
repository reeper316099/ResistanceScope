// Overview: organism x drug-class heatmap and a two-organism compare mode. All numbers and sentences come from Go.
import { api } from "../api.js";
import { createCompareGraphic } from "../charts/compareGraphic.js";
import { createHeatmap } from "../charts/heatmap.js";
import { csvButton, estimateCell, pngButton, selectField, whatThisShows } from "../components.js";
import { h } from "../dom.js";
import { isShown } from "../format.js";
import { createPanel, renderState } from "../panel.js";
import { createTable } from "../table.js";

let benchSwitched = false;

export function createOverviewView(ctx) {
  const t = ctx.thresholds;
  const root = h("div", { class: "view" });
  root.append(h("div", { class: "view-head" }, h("h1", null, "Overview")));
  const heatPanel = createPanel("Organism × drug class", { subtitle: "Share of sequenced isolates with at least one gene for the class", className: "span-2" });
  const comparePanel = createPanel("Compare two organisms", { subtitle: "Same genes side by side, with 95% intervals", className: "span-2" });
  root.append(h("div", { class: "grid" }, heatPanel.root, comparePanel.root));

  let colSort = "highest", rowSort = "isolates", colLimit = 20, aId = 0, bId = 0;
  let orgs = []; // organisms by number of isolates, from the first (default-sorted) load
  let heatPng = null;
  let alive = true;
  let compareStarted = false;
  const limitParam = () => (colLimit >= 999 ? 0 : colLimit);

  async function drawHeat() {
    let model;
    try { model = await api.overview(ctx.scope(), colSort, rowSort, limitParam()); }
    catch (e) { renderState(heatPanel.body, { status: "error", message: e.message, retry: drawHeat }); return; }
    if (!alive) return;
    if (orgs.length === 0) {
      orgs = model.matrix.organisms;
      aId = orgs[0]?.taxonId ?? 0;
      bId = orgs[1]?.taxonId ?? 0;
    }
    const m = model.matrix;
    const controls = h("div", { class: "controls" },
      selectField("Sort columns by", model.columnOptions, colSort, (v) => { colSort = v; void drawHeat(); }),
      selectField("Sort rows by", model.rowOptions, rowSort, (v) => { rowSort = v; void drawHeat(); }),
      selectField("Classes shown", [{ value: "12", label: "Top 12" }, { value: "20", label: "Top 20" }, { value: "999", label: "All" }], String(colLimit), (v) => { colLimit = Number(v); void drawHeat(); }));
    renderState(heatPanel.body, m.organisms.length === 0 ? { status: "empty", message: "No organisms loaded." } : { status: "ready", data: null }, () => {
      const hm = createHeatmap(m, { thresholds: t,
        ariaLabel: "Heatmap of the share of isolates with at least one resistance gene per drug class, by organism",
        onOrganism: (id) => ctx.navigate({ view: "organism", taxonId: id }), onClass: (id) => ctx.navigate({ view: "drug-class", classId: id }) });
      heatPng = hm.toPngBase64;
      return h("div", null, controls, hm.element,
        h("p", { class: "muted small" }, "Click an organism or a drug-class name to open its view. Hover a cell for k of n and the 95% interval. Organisms are sequenced very unevenly; compare cells together with their n."),
        whatThisShows(model.narrative));
    });
    heatPanel.setActions([heatPng ? pngButton(ctx, () => heatPng?.() ?? "", "heatmap") : null,
      csvButton(ctx, () => api.exportOverviewCsv(ctx.scope(), colSort, rowSort, limitParam()))]);
    if (model.failures.length > 0)
      heatPanel.body.append(h("p", { class: "filter-note", role: "alert" }, `${model.failures.length} organism file(s) could not be loaded: ${model.failures.join(" ")}`));
    if (m.organisms.length > 0) { performance.mark("rs-overview-ready"); api.mark("rs-overview-ready");
      // Benchmark runs only (RS_BENCH=1): switch to the Organism view once and report how long it took.
      if (ctx.bench && !benchSwitched) { benchSwitched = true; setTimeout(() => { performance.mark("rs-switch-start"); api.mark("rs-switch-start"); ctx.navigate({ view: "organism", taxonId: null }); }, 400); } }
    if (!compareStarted) { compareStarted = true; void drawCompare(); }
  }

  async function drawCompare() {
    const options = orgs.map((o) => ({ value: String(o.taxonId), label: o.name }));
    const picks = h("div", { class: "controls" },
      selectField("Organism A (blue)", options, String(aId), (v) => { aId = Number(v); void drawCompare(); }),
      selectField("Organism B (orange)", options, String(bId), (v) => { bId = Number(v); void drawCompare(); }));
    if (aId === bId) {
      renderState(comparePanel.body, { status: "empty", message: "Pick two different organisms." });
      comparePanel.body.prepend(picks);
      comparePanel.setActions([]);
      return;
    }
    let cm;
    try { cm = await api.compare(aId, bId, ctx.scope()); }
    catch (e) { renderState(comparePanel.body, { status: "error", message: e.message, retry: drawCompare }); return; }
    if (!alive) return;
    const first = (name) => name.split(" ")[0] ?? "";
    const table = createTable({
      caption: `${cm.a.name} compared with ${cm.b.name}`, rows: cm.rows, rowId: (r) => r.gene.geneId, defaultSort: { id: "rank", dir: "desc" },
      emptyMessage: "No genes to compare.", onRowClick: (r) => ctx.navigate({ view: "gene", geneId: r.gene.geneId }),
      columns: [
        { id: "gene", header: "Gene", sortValue: (r) => r.gene.symbol.toLowerCase(), cell: (r) => h("strong", null, r.gene.symbol) },
        { id: "a", header: cm.a.name, sortValue: (r) => (r.a && isShown(r.a) ? r.a.p : -1), cell: (r) => (r.a ? estimateCell(r.a, t.lowConfidenceN) : h("span", { class: "muted" }, "not reported")) },
        { id: "b", header: cm.b.name, sortValue: (r) => (r.b && isShown(r.b) ? r.b.p : -1), cell: (r) => (r.b ? estimateCell(r.b, t.lowConfidenceN) : h("span", { class: "muted" }, "not reported")) },
        { id: "rank", header: "Intervals", sortValue: (r) => r.rank, cell: (r) => createCompareGraphic(r.a, r.b, cm.axisMax, r.description) },
        { id: "diff", header: "Difference", sortValue: (r) => r.difference, cell: (r) => h("span", { class: `badge ${r.difference === "a-higher" || r.difference === "b-higher" ? "badge-diff" : "badge-neutral"}` },
          r.difference === "a-higher" ? `${first(cm.a.name) || "A"} higher` : r.difference === "b-higher" ? `${first(cm.b.name) || "B"} higher` : r.difference === "overlap" ? "overlap: no clear difference" : "cannot compare") },
      ],
    });
    renderState(comparePanel.body, { status: "ready", data: null }, () => h("div", null, picks, table.element,
      h("p", { class: "muted small" }, `Dots = estimate (hollow = low confidence), lines = 95% interval, one shared 0–axis scale. A difference is only called when the intervals do not overlap. "Not reported" means seen in fewer than ${t.minCellN} isolates, or none.`),
      whatThisShows(cm.narrative)));
    comparePanel.setActions([csvButton(ctx, () => api.exportCompareCsv(aId, bId, ctx.scope()))]);
  }

  for (const p of [heatPanel, comparePanel]) renderState(p.body, { status: "loading" });
  void drawHeat();

  return {
    element: root,
    dispose: () => { alive = false; },
    primaryCsv: () => api.exportOverviewCsv(ctx.scope(), colSort, rowSort, limitParam()),
    primaryPng: () => (heatPng ? { getBase64: () => heatPng?.() ?? "", fileBase: "heatmap" } : null),
  };
}
