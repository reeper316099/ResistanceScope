// Organism view: pick a bacterium and see its genes, drug classes, trends, geography and sources.
// Go computes every number, order and sentence; this file lays them out and wires the controls.
import { api } from "../api.js";
import { createPrevalenceBars } from "../charts/prevalenceBars.js";
import { createSourceBreakdown } from "../charts/sourceBar.js";
import { createSparkline } from "../charts/sparkline.js";
import { createTrendChart } from "../charts/trendChart.js";
import { createWorldMap } from "../charts/worldMap.js";
import { csvButton, estimateCell, filterNote, pngButton, selectField, whatThisShows } from "../components.js";
import { externalLink, h } from "../dom.js";
import { formatCount, isShown } from "../format.js";
import { createPanel, renderState } from "../panel.js";
import { SelectionStore } from "../selection.js";
import { createTable } from "../table.js";
import { meter } from "../viewUtils.js";

export function createOrganismView(ctx, requestedId) {
  const t = ctx.thresholds;
  const selection = new SelectionStore();
  const root = h("div", { class: "view" });
  const pickerHost = h("div");
  root.append(h("div", { class: "view-head" }, h("h1", null, "Organism view"), pickerHost));
  const header = createPanel("Organism", { className: "span-2" });
  const sources = createPanel("Isolation sources", { subtitle: "Where the sequenced isolates came from" });
  const tablePanel = createPanel("Resistance genes found", { subtitle: "Share of this organism's isolates carrying each gene", className: "span-2" });
  const classPanel = createPanel("Drug classes", { subtitle: "Share of isolates with at least one gene for the class" });
  const trendPanel = createPanel("Trend over time", { subtitle: "In the data available, by collection year", className: "span-2" });
  const mapPanel = createPanel("Geography", { subtitle: "Where the sequenced isolates were collected", className: "span-2" });
  const panels = [header, sources, tablePanel, classPanel, trendPanel, mapPanel];
  root.append(h("div", { class: "grid" }, header.root, sources.root, classPanel.root, tablePanel.root, trendPanel.root, mapPanel.root));

  let taxonId = requestedId, orgName = "this organism";
  let alive = true;
  let view = null; // latest Go answer for the current filters
  let sourceFilter = "", classFilter = "", text = "", trendIds = [], mapMode = "count";
  let table = null, tableShell = null, tableHost = h("div");
  let tableSort = { id: "prev", dir: "desc" };
  let trendHandle = null, classHandle = null, mapHandle = null;
  const filterArgs = () => [taxonId, ctx.scope(), sourceFilter, classFilter, text];
  const fail = (panel, e, retry) => renderState(panel.body, { status: "error", message: e.message, retry });
  const destroyCharts = () => { trendHandle?.destroy(); classHandle?.destroy(); mapHandle?.destroy(); trendHandle = classHandle = mapHandle = null; };

  // ---- panels ----
  function drawHeader() {
    const f = view.facts, cov = view.coverage;
    header.setActions([externalLink(`https://www.ncbi.nlm.nih.gov/Taxonomy/Browser/wwwtax.cgi?id=${f.taxonId}`, "NCBI Taxonomy")]);
    renderState(header.body, { status: "ready", data: null }, () => h("div", { class: "header-card" },
      h("dl", { class: "facts" },
        h("div", null, h("dt", null, "Taxon ID"), h("dd", null, String(f.taxonId))),
        h("div", null, h("dt", null, "Sequenced isolates"), h("dd", null, formatCount(f.isolateCount))),
        h("div", null, h("dt", null, "Years with data"), h("dd", null, f.years)),
        h("div", null, h("dt", null, "Common name"), h("dd", null, f.commonName ?? "not available"))),
      h("div", { class: "coverage" }, h("h3", null, "Data coverage"),
        meter("Collection year known", cov.withYear.k / Math.max(1, cov.withYear.n), `${formatCount(cov.withYear.k)} of ${formatCount(cov.withYear.n)}`),
        meter("Country known", cov.withCountry.k / Math.max(1, cov.withCountry.n), `${formatCount(cov.withCountry.k)} of ${formatCount(cov.withCountry.n)}`),
        h("p", { class: "muted small" }, view.coverageText))));
  }

  function drawSources() {
    renderState(sources.body, view.sources.length === 0 ? { status: "empty", message: "No source information is available." } : { status: "ready", data: view.sources }, (data) =>
      h("div", null, createSourceBreakdown(data, { selected: sourceFilter, onSelect: (src) => { sourceFilter = src; void refresh(["sources", "table"]); } }),
        h("p", { class: "muted small" }, 'Sources are sorted from free-text labels; "Other / unknown" is everything that could not be classified.'),
        sourceFilter ? whatThisShows(view.sourceNote) : null));
  }

  function drawClasses() {
    classHandle?.destroy(); classHandle = null;
    const state = view.classesState === "ready" ? { status: "ready", data: view.classes }
      : view.classesState === "empty" ? { status: "empty", message: "No drug-class genes were found for this organism." }
      : { status: "insufficient", message: `Only ${formatCount(view.facts.isolateCount)} isolates.` };
    renderState(classPanel.body, state, (data) => {
      const chart = createPrevalenceBars(data.map((r) => ({ id: r.id, label: r.name, estimate: r.estimate })), { ariaLabel: `Drug classes for ${orgName}` });
      classHandle = chart.handle;
      return h("div", null, chart.element, filterNote(sourceFilter ? "Not filtered by source: the data does not split drug classes by source." : ""), whatThisShows(view.classesText));
    });
    classPanel.setActions(classHandle ? [pngButton(ctx, () => classHandle?.toPngBase64() ?? "", "drug-classes")] : []);
  }

  function ensureTableShell() {
    if (tableShell) return;
    const search = h("div", { class: "field" }, h("label", { for: "gene-search" }, "Find a gene"),
      h("input", { id: "gene-search", type: "search", value: text, placeholder: "e.g. blaTEM, tet(A)…", oninput: (e) => {
        text = e.target.value;
        clearTimeout(searchTimer);
        searchTimer = setTimeout(() => void refresh(["table"]), 150);
      } }));
    tableHost = h("div");
    tableShell = h("div", null, h("div", { class: "controls" }, selectField("Drug class", view.classOptions, classFilter, (v) => { classFilter = v; void refresh(["table"]); }), search), tableHost);
    tablePanel.body.replaceChildren(tableShell);
  }
  let searchTimer;

  function drawTable() {
    ensureTableShell();
    table = createTable({
      caption: `Resistance genes in ${orgName}`, rows: view.genes, rowId: (r) => r.geneId, defaultSort: tableSort, pageSize: 40,
      onSortChange: (next) => { tableSort = next; }, emptyMessage: "No genes match this filter.",
      onRowClick: (r) => selection.set({ geneId: selection.value.geneId === r.geneId ? null : r.geneId }),
      columns: [
        { id: "trend", header: "In trend", sortValue: (r) => (trendIds.includes(r.geneId) ? 1 : 0), cell: (r) => h("input", { type: "checkbox", "aria-label": `Show ${r.symbol} in the trend chart`, checked: trendIds.includes(r.geneId),
          onclick: (e) => { e.stopPropagation(); toggleTrend(r.geneId, e.target.checked); } }) },
        { id: "gene", header: "Gene", sortValue: (r) => r.symbol.toLowerCase(), cell: (r) => h("div", null, h("strong", null, r.symbol),
          h("div", { class: "muted small" }, r.family === r.symbol ? "" : `family ${r.family}`, r.typeLabel ? ` · ${r.typeLabel}` : ""),
          h("button", { class: "link-button small", type: "button", onclick: (e) => { e.stopPropagation(); ctx.navigate({ view: "gene", geneId: r.geneId }); } }, "Open gene view")) },
        { id: "classes", header: "Drug classes", sortValue: (r) => r.classes.join(","), cell: (r) => (r.classes.length === 0 ? "not available" : r.classes.length > 3 ? `${r.classes.slice(0, 3).join(", ")} +${r.classes.length - 3}` : r.classes.join(", ")) },
        { id: "k", header: "Isolates with gene", numeric: true, sortValue: (r) => r.estimate.k, cell: (r) => `${formatCount(r.estimate.k)} of ${formatCount(r.estimate.n)}` },
        { id: "prev", header: "Prevalence (95% CI)", title: "Share of sequenced isolates carrying the gene, with a 95% Wilson confidence interval", sortValue: (r) => (isShown(r.estimate) ? r.estimate.p : -1), cell: (r) => estimateCell(r.estimate, t.lowConfidenceN) },
        { id: "spark", header: "Over time", title: "Each sparkline has its own scale; gaps = years with too few isolates", sortValue: () => 0, cell: (r) => createSparkline(r.spark, view.sparkYears, `${r.symbol} over time`) },
      ],
    });
    table.setSelected(selection.value.geneId);
    const noteScope = ctx.scope() === "core"
      ? 'Showing acquired resistance genes. Switch on "Include intrinsic genes" in the top bar to also count genes every member of a species carries (e.g. efflux pumps).'
      : "Including intrinsic ('plus') genes such as efflux pumps, which most isolates of a species carry.";
    tableHost.replaceChildren(...[
      sourceFilter ? h("p", { class: "filter-note" }, `Counts below use only ${view.sources.find((s) => s.source === sourceFilter)?.label ?? sourceFilter} isolates. Sparklines always use all isolates.`) : null,
      h("p", { class: "muted small" }, noteScope), table.element, whatThisShows(view.genesText),
    ].filter(Boolean));
    tablePanel.setActions([csvButton(ctx, () => api.exportGenesCsv(...filterArgs()))]);
  }

  async function toggleTrend(geneId, on) {
    if (on) { if (trendIds.length >= 5) trendIds = [...trendIds.slice(1), geneId]; else if (!trendIds.includes(geneId)) trendIds = [...trendIds, geneId]; }
    else trendIds = trendIds.filter((id) => id !== geneId);
    await drawTrend();
    drawTable();
  }

  async function drawTrend() {
    trendHandle?.destroy(); trendHandle = null;
    let m;
    try { m = await api.organismTrend(taxonId, trendIds); } catch (e) { fail(trendPanel, e, drawTrend); return; }
    if (!alive) return;
    renderState(trendPanel.body, m.state === "ready" ? { status: "ready", data: m } : { status: m.state, message: m.message }, (data) => {
      const chart = createTrendChart(data.series, { ariaLabel: `Prevalence over time of ${data.series.map((d) => d.label).join(", ")} in ${orgName}`, onSelect: (id) => selection.set({ geneId: id }) });
      trendHandle = chart.handle;
      chart.handle.highlight(data.series.some((d) => d.id === selection.value.geneId) ? selection.value.geneId : null);
      return h("div", null, chart.element, filterNote(sourceFilter ? "Not filtered by source: the data does not split years by source." : ""), whatThisShows(data.texts));
    });
    trendPanel.setActions(trendHandle ? [pngButton(ctx, () => trendHandle?.toPngBase64() ?? "", "trend")] : []);
  }

  async function drawMap() {
    mapHandle?.destroy(); mapHandle = null;
    let m;
    try { m = await api.organismMap(taxonId, ctx.scope(), mapMode, mapMode === "prevalence" ? (selection.value.geneId ?? "") : ""); } catch (e) { fail(mapPanel, e, drawMap); return; }
    if (!alive) return;
    if (m.empty) { renderState(mapPanel.body, { status: "empty", message: "None of these isolates has a usable country." }); mapPanel.setActions([]); return; }
    const modeSwitch = h("div", { class: "chips", role: "group", "aria-label": "Map mode" },
      ...[["count", "Isolates sampled"], ["prevalence", "Gene prevalence"]].map(([mode, label]) => h("button", { class: `chip${mapMode === mode ? " active" : ""}`, type: "button", "aria-pressed": String(mapMode === mode), onclick: () => { mapMode = mode; void drawMap(); } }, label)));
    const genePicker = mapMode === "prevalence" ? selectField("Gene", m.genes.map((g) => ({ value: g.id, label: g.symbol })), m.geneId, (v) => selection.set({ geneId: v })) : null;
    let map;
    try { map = await createWorldMap({ thresholds: t, ariaLabel: m.ariaLabel, onSelect: (iso) => selection.set({ country: iso }) }); } catch (e) { fail(mapPanel, e, drawMap); return; }
    if (!alive) return;
    mapHandle = map;
    map.update(mapMode, m.data);
    map.setSelected(selection.value.country);
    renderState(mapPanel.body, { status: "ready", data: null }, () => h("div", null, h("div", { class: "controls" }, modeSwitch, genePicker), map.element,
      m.undrawn > 0 ? h("p", { class: "muted small" }, `${m.undrawn} small countries or territories with isolates are too small to draw; they are in the table below the map.`) : null,
      filterNote(sourceFilter ? "Not filtered by source: the data does not split countries by source." : ""), whatThisShows(m.narrative)));
    mapPanel.setActions([pngButton(ctx, () => mapHandle?.toPngBase64() ?? "", "map")]);
  }

  // ---- data flow ----
  /** Asks Go for the table data for the current filters and redraws the named parts. */
  async function refresh(parts) {
    try { view = await api.organismView(...filterArgs()); } catch (e) { fail(tablePanel, e, () => refresh(parts)); return; }
    if (!alive) return;
    if (parts.includes("sources")) drawSources();
    if (parts.includes("table")) drawTable();
  }

  const unsubscribe = selection.subscribe((sel) => {
    table?.setSelected(sel.geneId);
    trendHandle?.highlight(sel.geneId !== null && trendIds.includes(sel.geneId) ? sel.geneId : null);
    mapHandle?.setSelected(sel.country);
    if (mapMode === "prevalence") void drawMap();
  });

  async function load() {
    for (const p of panels) renderState(p.body, { status: "loading" });
    try {
      const list = await api.organismList();
      if (taxonId === null || taxonId === undefined) taxonId = list[0]?.taxonId ?? 0;
      pickerHost.replaceChildren(selectField("Organism", list.map((o) => ({ value: String(o.taxonId), label: o.label })), String(taxonId), (v) => ctx.navigate({ view: "organism", taxonId: Number(v) })));
      view = await api.organismView(...filterArgs());
    } catch (e) { for (const p of panels) fail(p, e, load); return; }
    if (!alive) return;
    orgName = view.facts.name;
    header.root.setAttribute("aria-label", orgName);
    header.root.querySelector("h2").textContent = orgName;
    tableShell = null;
    destroyCharts();
    trendIds = [...view.defaultTrendIds];
    drawHeader(); drawSources(); drawTable(); drawClasses();
    await Promise.all([drawTrend(), drawMap()]);
    if (!alive) return;
    performance.mark("rs-organism-ready");
    api.mark("rs-organism-ready");
  }
  void load();

  return {
    element: root,
    dispose: () => { alive = false; clearTimeout(searchTimer); unsubscribe(); destroyCharts(); },
    primaryCsv: () => api.exportGenesCsv(...filterArgs()),
    primaryPng: () => (trendHandle ? { getBase64: () => trendHandle?.toPngBase64() ?? "", fileBase: "trend" } : null),
  };
}
