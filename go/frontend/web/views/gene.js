// Gene view: what a gene is, which organisms carry it, and how it varies over time and place.
// Go computes every number and sentence; this file lays them out.
import { api } from "../api.js";
import { createPrevalenceBars } from "../charts/prevalenceBars.js";
import { createTrendChart } from "../charts/trendChart.js";
import { createWorldMap } from "../charts/worldMap.js";
import { csvButton, estimateCell, pngButton, selectField, whatThisShows } from "../components.js";
import { externalLink, h } from "../dom.js";
import { formatCount, isShown } from "../format.js";
import { createPanel, renderState } from "../panel.js";
import { SelectionStore } from "../selection.js";
import { createTable } from "../table.js";

export function createGeneView(ctx, geneId) {
  const t = ctx.thresholds;
  const selection = new SelectionStore();
  const root = h("div", { class: "view" });
  const pickerHost = h("div");
  root.append(h("div", { class: "view-head" }, h("h1", null, "Gene view"), pickerHost));
  const header = createPanel("Gene", { className: "span-2" });
  const orgPanel = createPanel("Which organisms carry it", { subtitle: "Share of each organism's isolates carrying the gene" });
  const relatedPanel = createPanel("Related genes", { subtitle: "Other genes in the same family" });
  const trendPanel = createPanel("Trend over time", { subtitle: "All organisms in the data pooled", className: "span-2" });
  const mapPanel = createPanel("Geography", { subtitle: "Where isolates with the gene were collected", className: "span-2" });
  const panels = [header, orgPanel, relatedPanel, trendPanel, mapPanel];
  root.append(h("div", { class: "grid" }, header.root, orgPanel.root, relatedPanel.root, trendPanel.root, mapPanel.root));

  let alive = true, view = null, symbol = geneId;
  let mapMode = "prevalence", mapOrganism = 0;
  let trendHandle = null, barHandle = null, mapHandle = null;
  const fail = (panel, e, retry) => renderState(panel.body, { status: "error", message: e.message, retry });

  function drawHeader() {
    const g = view.header;
    renderState(header.body, { status: "ready", data: null }, () => h("div", { class: "header-card" },
      h("dl", { class: "facts" },
        h("div", null, h("dt", null, "Symbol"), h("dd", null, g.symbol)),
        h("div", null, h("dt", null, "Aliases"), h("dd", null, g.aliases.length > 0 ? g.aliases.join(", ") : "none listed")),
        h("div", null, h("dt", null, "Family"), h("dd", null, g.family)),
        h("div", null, h("dt", null, "Type"), h("dd", null, g.typeLabel || "gene")),
        h("div", null, h("dt", null, "Mechanism"), h("dd", { class: "muted" }, "not available (not provided by the NCBI data)")),
        h("div", null, h("dt", null, "Description"), h("dd", null, g.productName ?? "not available")),
        h("div", null, h("dt", null, "Drug classes"), h("dd", null, g.classes.length > 0 ? g.classes.join("; ") : "not available")),
        h("div", null, h("dt", null, "Reference"), h("dd", null,
          g.refseqProtein ? externalLink(`https://www.ncbi.nlm.nih.gov/protein/${g.refseqProtein}`, `RefSeq ${g.refseqProtein}`) : h("span", { class: "muted" }, "RefSeq accession not available"),
          " · ", externalLink("https://www.ncbi.nlm.nih.gov/pathogens/refgene/", "NCBI Reference Gene Catalog")))),
      g.scopeNote ? h("p", { class: "filter-note" }, g.scopeNote) : null,
      h("p", { class: "muted small" }, "A gene call is a genotype prediction. It does not prove that an isolate is resistant to any drug.")));
    header.root.querySelector("h2").textContent = g.symbol;
    header.root.setAttribute("aria-label", g.symbol);
    relatedPanel.root.querySelector(".card-sub").textContent = `Other genes in the ${g.family} family`;
  }

  function drawRelated() {
    renderState(relatedPanel.body, view.related.length === 0 ? { status: "empty", message: "No other genes share this family." } : { status: "ready", data: view.related }, (rows) =>
      h("ul", { class: "link-list" }, ...rows.map((g) => h("li", null, h("button", { class: "link-button", type: "button", onclick: () => ctx.navigate({ view: "gene", geneId: g.id }) }, g.symbol))),
        view.relatedMore > 0 ? h("li", { class: "muted" }, `…and ${view.relatedMore} more`) : null));
  }

  function drawOrganisms() {
    barHandle?.destroy(); barHandle = null;
    renderState(orgPanel.body, view.orgState === "ready" ? { status: "ready", data: view.organisms } : { status: "insufficient", message: view.orgMessage }, (rows) => {
      const chart = createPrevalenceBars(rows.map((r) => ({ id: String(r.taxonId), label: r.name, estimate: r.estimate })), {
        ariaLabel: `Share of isolates carrying ${symbol} in each organism`, onSelect: (id) => ctx.navigate({ view: "organism", taxonId: Number(id) }) });
      barHandle = chart.handle;
      const table = createTable({ caption: `${symbol} by organism`, rows, rowId: (r) => String(r.taxonId), defaultSort: { id: "prev", dir: "desc" }, emptyMessage: "No organisms.",
        onRowClick: (r) => ctx.navigate({ view: "organism", taxonId: r.taxonId }),
        columns: [
          { id: "org", header: "Organism", sortValue: (r) => r.name, cell: (r) => r.name },
          { id: "k", header: "Isolates with gene", numeric: true, sortValue: (r) => r.estimate.k, cell: (r) => `${formatCount(r.estimate.k)} of ${formatCount(r.estimate.n)}` },
          { id: "prev", header: "Prevalence (95% CI)", sortValue: (r) => (isShown(r.estimate) ? r.estimate.p : -1), cell: (r) => estimateCell(r.estimate, t.lowConfidenceN) },
        ] });
      return h("div", null, chart.element, table.element,
        view.notReported.length > 0 ? h("p", { class: "muted small" }, `Not reported (seen in fewer than ${t.minCellN} isolates, or none): ${view.notReported.join(", ")}.`) : null,
        view.orgText ? whatThisShows(view.orgText) : null);
    });
    orgPanel.setActions([barHandle ? pngButton(ctx, () => barHandle?.toPngBase64() ?? "", `${symbol}-by-organism`) : null, csvButton(ctx, () => api.exportGeneCsv(geneId))]);
    if (view.failures.length > 0)
      orgPanel.body.append(h("p", { class: "filter-note", role: "alert" }, `${view.failures.length} organism file(s) could not be loaded and are missing here: ${view.failures.join(" ")}`));
  }

  function drawTrend() {
    trendHandle?.destroy(); trendHandle = null;
    renderState(trendPanel.body, view.trendState === "ready" ? { status: "ready", data: view.trend } : { status: "insufficient", message: view.trendMessage }, (points) => {
      const chart = createTrendChart([{ id: geneId, label: symbol, points }], { ariaLabel: `Pooled prevalence of ${symbol} over time` });
      trendHandle = chart.handle;
      return h("div", null, chart.element, whatThisShows(view.trendText));
    });
    trendPanel.setActions(trendHandle ? [pngButton(ctx, () => trendHandle?.toPngBase64() ?? "", `${symbol}-trend`)] : []);
  }

  async function drawMap() {
    mapHandle?.destroy(); mapHandle = null;
    let m, map;
    try {
      m = await api.geneMap(geneId, mapOrganism, mapMode);
      map = await createWorldMap({ thresholds: t, ariaLabel: m.ariaLabel, onSelect: (iso) => selection.set({ country: iso }) });
    } catch (e) { fail(mapPanel, e, drawMap); return; }
    if (!alive) return;
    mapHandle = map;
    map.update(mapMode, m.data);
    map.setSelected(selection.value.country);
    const modeSwitch = h("div", { class: "chips", role: "group", "aria-label": "Map mode" },
      ...[["prevalence", "Gene prevalence"], ["count", "Isolates sampled"]].map(([mode, label]) => h("button", { class: `chip${mapMode === mode ? " active" : ""}`, type: "button", "aria-pressed": String(mapMode === mode), onclick: () => { mapMode = mode; void drawMap(); } }, label)));
    renderState(mapPanel.body, { status: "ready", data: null }, () => h("div", null,
      h("div", { class: "controls" }, modeSwitch, selectField("Organism", view.mapOrganisms, String(mapOrganism), (v) => { mapOrganism = Number(v); void drawMap(); })),
      map.element, m.undrawn > 0 ? h("p", { class: "muted small" }, `${m.undrawn} small countries or territories with isolates are too small to draw; they are in the table below the map.`) : null,
      whatThisShows(m.narrative)));
    mapPanel.setActions([pngButton(ctx, () => mapHandle?.toPngBase64() ?? "", `${symbol}-map`)]);
  }

  const unsubscribe = selection.subscribe((sel) => mapHandle?.setSelected(sel.country));

  async function load() {
    for (const p of panels) renderState(p.body, { status: "loading" });
    try {
      if (!geneId) {
        const list = await api.geneList("all");
        const preferred = ["blaKPC-2", "mecA", "blaCTX-M-15", "vanA"].find((id) => list.some((g) => g.id === id));
        geneId = preferred ?? list[0]?.id ?? "";
      }
      const list = await api.geneList(ctx.scope());
      pickerHost.replaceChildren(selectField("Gene", list.some((g) => g.id === geneId) ? list.map((g) => ({ value: g.id, label: g.symbol })) : [{ value: geneId, label: geneId }, ...list.map((g) => ({ value: g.id, label: g.symbol }))], geneId, (v) => ctx.navigate({ view: "gene", geneId: v })));
      view = await api.geneView(geneId);
    } catch (e) { for (const p of panels) fail(p, e, load); return; }
    if (!alive) return;
    symbol = view.header.symbol;
    drawHeader(); drawRelated(); drawOrganisms(); drawTrend();
    await drawMap();
    if (alive) { performance.mark("rs-gene-ready"); api.mark("rs-gene-ready"); }
  }
  void load();

  return {
    element: root,
    dispose: () => { alive = false; unsubscribe(); trendHandle?.destroy(); barHandle?.destroy(); mapHandle?.destroy(); },
    primaryCsv: () => api.exportGeneCsv(geneId),
    primaryPng: () => (mapHandle ? { getBase64: () => mapHandle?.toPngBase64() ?? "", fileBase: `${symbol}-map` } : null),
  };
}
