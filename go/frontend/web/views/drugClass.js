// Drug class view: which genes confer resistance to a class, which organisms are most affected, and the trend.
import { api } from "../api.js";
import { createPrevalenceBars } from "../charts/prevalenceBars.js";
import { createTrendChart } from "../charts/trendChart.js";
import { csvButton, pngButton, selectField, whatThisShows } from "../components.js";
import { h } from "../dom.js";
import { createPanel, renderState } from "../panel.js";
import { createTable } from "../table.js";

export function createDrugClassView(ctx, requestedId) {
  const root = h("div", { class: "view" });
  const pickerHost = h("div");
  root.append(h("div", { class: "view-head" }, h("h1", null, "Drug class view"), pickerHost));
  const infoPanel = createPanel("Drug class", { className: "span-2" });
  const genesPanel = createPanel("Genes that confer resistance", { subtitle: "Genes whose catalog entry lists this class", className: "span-2" });
  const orgPanel = createPanel("Organisms most affected", { subtitle: "Share of isolates with at least one gene for the class" });
  const trendPanel = createPanel("Trend for one organism", { subtitle: "Class-level prevalence by collection year" });
  const panels = [infoPanel, genesPanel, orgPanel, trendPanel];
  root.append(h("div", { class: "grid" }, infoPanel.root, orgPanel.root, trendPanel.root, genesPanel.root));

  let classId = requestedId, alive = true, view = null, trendOrg = 0, barHandle = null, trendHandle = null;
  const fail = (panel, e, retry) => renderState(panel.body, { status: "error", message: e.message, retry });

  function drawInfo() {
    infoPanel.root.querySelector("h2").textContent = view.label;
    infoPanel.root.setAttribute("aria-label", view.label);
    renderState(infoPanel.body, { status: "ready", data: null }, () => h("div", { class: "header-card" }, h("p", null, view.intro),
      h("p", { class: "muted small" }, "Classes come from the NCBI AMRFinderPlus catalog. A gene with several classes appears under each. A gene call is a genotype prediction, not proof of resistance, and this tool is not for choosing treatment.")));
  }

  function drawGenes() {
    const table = createTable({ caption: `Genes listed for ${view.label}`, rows: view.genes, rowId: (g) => g.geneId, defaultSort: { id: "gene", dir: "asc" }, pageSize: 40,
      emptyMessage: "No genes in the data list this class (try including intrinsic genes in the top bar).", onRowClick: (g) => ctx.navigate({ view: "gene", geneId: g.geneId }),
      columns: [
        { id: "gene", header: "Gene", sortValue: (g) => g.symbol.toLowerCase(), cell: (g) => h("div", null, h("strong", null, g.symbol), h("div", { class: "muted small" }, g.typeLabel)) },
        { id: "family", header: "Family", sortValue: (g) => g.family.toLowerCase(), cell: (g) => g.family },
        { id: "classes", header: "All drug classes", sortValue: (g) => g.classes.join(","), cell: (g) => g.classes.join(", ") },
        { id: "desc", header: "Description", sortValue: (g) => g.productName ?? "", cell: (g) => g.productName ?? "not available" },
      ] });
    renderState(genesPanel.body, view.genes.length === 0 ? { status: "empty", message: "No genes in the data list this class." } : { status: "ready", data: null }, () => table.element);
    genesPanel.setActions([csvButton(ctx, () => api.exportDrugClassCsv(classId, ctx.scope(), "genes"))]);
  }

  function drawOrganisms() {
    barHandle?.destroy(); barHandle = null;
    renderState(orgPanel.body, view.orgState === "ready" ? { status: "ready", data: view.organisms } : { status: "empty", message: view.orgMessage }, (rows) => {
      const chart = createPrevalenceBars(rows.map((r) => ({ id: String(r.taxonId), label: r.name, estimate: r.estimate })), {
        ariaLabel: `Organisms by share with ${view.label} genes`, onSelect: (id) => { trendOrg = Number(id); void drawTrend(); } });
      barHandle = chart.handle;
      return h("div", null, chart.element, view.orgText ? whatThisShows(view.orgText) : null);
    });
    orgPanel.setActions([barHandle ? pngButton(ctx, () => barHandle?.toPngBase64() ?? "", `${view.label}-organisms`) : null, csvButton(ctx, () => api.exportDrugClassCsv(classId, ctx.scope(), "organisms"))]);
  }

  async function drawTrend() {
    trendHandle?.destroy(); trendHandle = null;
    const picker = selectField("Organism", view.trendOrganisms, String(trendOrg), (v) => { trendOrg = Number(v); void drawTrend(); });
    let m;
    try { m = await api.drugClassTrend(classId, trendOrg, ctx.scope()); } catch (e) { fail(trendPanel, e, drawTrend); return; }
    if (!alive) return;
    renderState(trendPanel.body, m.state === "ready" ? { status: "ready", data: m } : { status: "insufficient", message: m.message }, (data) => {
      const chart = createTrendChart([{ id: classId, label: data.label, points: data.points }], { ariaLabel: `${data.label} over time in ${data.organism.name}` });
      trendHandle = chart.handle;
      return h("div", null, picker, chart.element, whatThisShows(data.text));
    });
    if (m.state !== "ready") trendPanel.body.prepend(picker);
    trendPanel.setActions(trendHandle ? [pngButton(ctx, () => trendHandle?.toPngBase64() ?? "", `${view.label}-trend`)] : []);
  }

  async function load() {
    for (const p of panels) renderState(p.body, { status: "loading" });
    try {
      const list = await api.drugClassList();
      if (!classId) classId = list.some((c) => c.value === "BETA-LACTAM") ? "BETA-LACTAM" : (list[0]?.value ?? "");
      pickerHost.replaceChildren(selectField("Drug class", list, classId, (v) => ctx.navigate({ view: "drug-class", classId: v })));
      view = await api.drugClassView(classId, ctx.scope());
    } catch (e) { for (const p of panels) fail(p, e, load); return; }
    if (!alive) return;
    trendOrg = view.defaultOrganism;
    drawInfo(); drawGenes(); drawOrganisms();
    await drawTrend();
    if (alive) { performance.mark("rs-drugclass-ready"); api.mark("rs-drugclass-ready"); }
  }
  void load();

  return {
    element: root,
    dispose: () => { alive = false; barHandle?.destroy(); trendHandle?.destroy(); },
    primaryCsv: () => api.exportDrugClassCsv(classId, ctx.scope(), "genes"),
    primaryPng: () => (barHandle ? { getBase64: () => barHandle?.toPngBase64() ?? "", fileBase: `${view?.label ?? "class"}-organisms` } : null),
  };
}
