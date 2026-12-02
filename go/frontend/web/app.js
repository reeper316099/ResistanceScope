// The application controller: loads the data, builds the shell (top bar, rail, banner, footer), routes
// between views, keeps history and preferences, and wires menu shortcuts and exports.
import { api } from "./api.js";
import { MENU_ACTIONS, MENU_EVENT_PREFIX } from "./bridge.js";
import { clear, h, setChildren, svg } from "./dom.js";
import { NavigationHistory } from "./history.js";
import { createSearchBox } from "./searchBox.js";
import { DEFAULT_PREFS, addRecent, typedEntry, validPrefs, validRecents } from "./storage.js";
import { applyTheme, currentTheme, systemTheme } from "./theme.js";
import { toast } from "./toast.js";
import { hideTooltip } from "./tooltip.js";
import { createAboutView } from "./views/about.js";
import { createDrugClassView } from "./views/drugClass.js";
import { createGeneView } from "./views/gene.js";
import { createOrganismView } from "./views/organism.js";
import { createOverviewView } from "./views/overview.js";

const BANNER_TEXT = "Counts come from public sequence databases and are not random samples. Prevalence here means share of sequenced isolates. Gene presence is not proof of resistance. Not for clinical decisions.";

/** Small line icons for the rail (the label text is hidden on narrow windows). */
function icon(kind) {
  const c = { fill: "none", stroke: "currentColor", "stroke-width": 1.8, "stroke-linecap": "round", "stroke-linejoin": "round" };
  const shapes = {
    organism: [svg("ellipse", { cx: 12, cy: 12, rx: 8, ry: 5, ...c }), svg("circle", { cx: 9, cy: 12, r: 0.8, ...c }), svg("circle", { cx: 14, cy: 11, r: 0.8, ...c }), svg("path", { d: "M4 12 H2 M22 12 H20", ...c })],
    gene: [svg("path", { d: "M7 3 C17 8 7 16 17 21 M17 3 C7 8 17 16 7 21 M9 8 H15 M9 16 H15", ...c })],
    "drug-class": [svg("rect", { x: 3, y: 8, width: 18, height: 8, rx: 4, ...c }), svg("path", { d: "M12 8 V16", ...c })],
    overview: [svg("rect", { x: 3, y: 3, width: 7, height: 7, ...c }), svg("rect", { x: 14, y: 3, width: 7, height: 7, ...c }), svg("rect", { x: 3, y: 14, width: 7, height: 7, ...c }), svg("rect", { x: 14, y: 14, width: 7, height: 7, ...c })],
    about: [svg("circle", { cx: 12, cy: 12, r: 9, ...c }), svg("path", { d: "M12 11 V17 M12 7.5 V7.6", ...c })],
  };
  return svg("svg", { viewBox: "0 0 24 24", width: 20, height: 20, "aria-hidden": "true" }, ...shapes[kind]);
}

const sameRoute = (a, b) => JSON.stringify(a) === JSON.stringify(b);

export async function startApp(root) {
  const prefsEntry = typedEntry("rs.prefs", validPrefs, DEFAULT_PREFS);
  const recentEntry = typedEntry("rs.recent", validRecents, []);
  let prefs = prefsEntry.get();
  applyTheme(prefs.theme ?? systemTheme());

  const showStatus = (title, message, retry) => root.replaceChildren(h("div", { class: "boot" }, h("h1", null, "ResistanceScope"), h("h2", null, title), h("p", null, message),
    retry ? h("button", { class: "btn", type: "button", onclick: retry }, "Try again") : null));

  const boot = async () => {
    showStatus("Loading data…", "Checking the bundled data files.");
    try {
      const [manifest, info] = await Promise.all([api.manifest(), api.appInfo()]);
      run(manifest, info);
    } catch (e) {
      showStatus("The data could not be loaded", e.message, () => void boot());
    }
  };

  function run(manifest, info) {
    const history = new NavigationHistory(sameRoute);
    let recents = recentEntry.get();
    let bannerHidden = false;
    let current = null;

    const report = (result) => {
      if (result.ok) toast(`Saved to ${result.path}`);
      else if (result.reason !== "cancelled") toast(result.message, "error");
    };
    const ctx = {
      manifest, thresholds: manifest.thresholds, scope: () => prefs.scope, bench: info.bench === true,
      navigate: (route) => go(route, true),
      openExternal: (url) => { void api.openExternal(url).then((r) => { if (!r.ok) toast(`Could not open the link: ${r.message}`, "error"); }); },
      /** getExport() returns a promise of {fileBase, text} (the CSV is built by Go) or null. */
      async exportCsv(getExport) {
        try {
          const exp = await getExport();
          if (!exp) { toast("There is no table to export in this view."); return; }
          report(await api.saveFile({ kind: "csv", suggestedName: `${exp.fileBase}.csv`, text: exp.text, dataBase64: "" }));
        } catch (e) { toast(e.message, "error"); }
      },
      async exportPng(getBase64, fileBase) {
        try {
          const dataBase64 = await getBase64();
          if (dataBase64 === "") { toast("There is nothing to export yet.", "error"); return; }
          report(await api.saveFile({ kind: "png", suggestedName: `${fileBase}.png`, text: "", dataBase64 }));
        } catch (e) { toast(e.message ?? "The image could not be created.", "error"); }
      },
    };

    // ---- shell ----
    const viewHost = h("div", { class: "view-host", id: "view-host", tabindex: -1 });
    const search = createSearchBox((r) => {
      recents = addRecent(recents, { kind: r.kind, id: r.id, label: r.label });
      recentEntry.set(recents);
      drawRail();
      go(routeFor(r.kind, r.id), true);
    });
    const routeFor = (kind, id) => kind === "organism" ? { view: "organism", taxonId: Number(id) } : kind === "gene" ? { view: "gene", geneId: id } : { view: "drug-class", classId: id };

    const scopeBox = h("input", { id: "scope-toggle", type: "checkbox", checked: prefs.scope === "all",
      onchange: (e) => { prefs = { ...prefs, scope: e.target.checked ? "all" : "core" }; prefsEntry.set(prefs); rerender(); } });
    const themeButton = h("button", { class: "icon-button", type: "button", "aria-label": "Toggle dark mode", title: "Toggle dark mode (Ctrl/Cmd+D)", onclick: () => toggleTheme() }, "◐");
    const caveatButton = h("button", { class: "btn btn-small", type: "button", onclick: () => { bannerHidden = false; drawBanner(); } }, "Data caveats");
    const topbar = h("header", { class: "topbar" },
      h("div", { class: "brand" }, h("span", { class: "logo", "aria-hidden": "true" }, "◉"),
        h("div", null, h("strong", null, "ResistanceScope"), h("div", { class: "tagline" }, "Which resistance genes are spreading, where, and how much to trust the picture"))),
      search.element,
      h("label", { class: "toggle", for: "scope-toggle", title: "Also count genes that nearly every member of a species carries (e.g. efflux pumps)" }, scopeBox, " Include intrinsic genes"),
      caveatButton, themeButton,
      h("span", { class: "data-label", title: "Version and build date of the bundled data" }, `Data: v${manifest.dataVersion}, ${manifest.builtAt.slice(0, 10)}`));

    const bannerHost = h("div", { class: "banner-host" });
    const drawBanner = () => {
      setChildren(bannerHost, bannerHidden ? null : h("div", { class: "banner", role: "note" }, h("span", null, BANNER_TEXT, " "),
        h("button", { class: "link-button", type: "button", onclick: () => go({ view: "about", section: "limitations" }, true) }, "Read the full explanation"),
        h("button", { class: "icon-button small", type: "button", "aria-label": "Hide this notice for now", onclick: () => { bannerHidden = true; drawBanner(); } }, "×")));
      caveatButton.hidden = !bannerHidden;
    };

    const rail = h("nav", { class: "rail", "aria-label": "Views" });
    const footer = h("footer", { id: "data-footer" }, `Data: v${manifest.dataVersion} · built ${manifest.builtAt.slice(0, 10)} · App v${info.version}`);
    root.replaceChildren(h("div", { class: "app" }, topbar, rail, h("main", { class: "workspace" }, bannerHost, viewHost), footer));

    // ---- routing ----
    const build = (route) => {
      switch (route.view) {
        case "organism": return createOrganismView(ctx, route.taxonId);
        case "gene": return createGeneView(ctx, route.geneId);
        case "drug-class": return createDrugClassView(ctx, route.classId);
        case "overview": return createOverviewView(ctx);
        case "about": return createAboutView(ctx, route.section);
      }
      return createOverviewView(ctx);
    };
    function show(route) {
      current?.dispose();
      hideTooltip(); // a tooltip over a removed element would otherwise stay on screen
      clear(viewHost);
      current = build(route);
      viewHost.append(current.element);
      drawRail();
      if (route.view !== "about") viewHost.scrollTo({ top: 0 });
    }
    function go(route, record) { if (record) history.push(route); show(route); }
    function rerender() { const r = history.current; if (r) show(r); }

    function drawRail() {
      const route = history.current;
      const item = (view, label, shortcut, target) => h("button", { class: `rail-item${route?.view === view ? " active" : ""}`, type: "button",
        "aria-current": route?.view === view ? "page" : null, title: `${label} (${shortcut})`, "aria-label": label, onclick: () => go(target, true) },
        icon(view), h("span", { class: "rail-label" }, label));
      const move = (label, enabled, onClick, glyph) => h("button", { class: "icon-button", type: "button", disabled: !enabled, "aria-label": label, title: label, onclick: onClick }, glyph);
      const recentItems = recents.map((r) => h("li", null, h("button", { class: "link-button", type: "button", title: `${r.kind}: ${r.label}`, onclick: () => go(routeFor(r.kind, r.id), true) }, r.label)));
      setChildren(rail,
        h("div", { class: "rail-nav" },
          item("organism", "Organism", "Ctrl/Cmd+1", { view: "organism", taxonId: null }), item("gene", "Gene", "Ctrl/Cmd+2", { view: "gene", geneId: null }),
          item("drug-class", "Drug class", "Ctrl/Cmd+3", { view: "drug-class", classId: null }), item("overview", "Overview", "Ctrl/Cmd+4", { view: "overview" }),
          item("about", "About & limits", "Help menu", { view: "about" })),
        h("div", { class: "rail-history" }, move("Back (Alt+Left)", history.canGoBack, () => goBack(), "←"), move("Forward (Alt+Right)", history.canGoForward, () => goForward(), "→")),
        recentItems.length > 0 ? h("div", { class: "rail-recent" }, h("div", { class: "rail-recent-head" }, h("h3", null, "Recent searches"),
          h("button", { class: "link-button small", type: "button", title: "Remove the saved list of recent searches from this device", onclick: () => { recents = []; recentEntry.set(recents); drawRail(); } }, "Clear")),
          h("ul", null, ...recentItems)) : null);
    }
    function goBack() { const r = history.back(); if (r) show(r); }
    function goForward() { const r = history.forward(); if (r) show(r); }
    function toggleTheme() {
      const next = currentTheme() === "dark" ? "light" : "dark";
      applyTheme(next);
      prefs = { ...prefs, theme: next };
      prefsEntry.set(prefs);
      rerender(); // charts read theme colours when they are drawn
    }

    // ---- menu actions (native menu and keyboard shortcuts) ----
    const actions = {
      "export-csv": () => { if (current?.primaryCsv) void ctx.exportCsv(current.primaryCsv); else toast("There is no table to export in this view."); },
      "export-png": () => { const exp = current?.primaryPng?.(); if (exp) void ctx.exportPng(exp.getBase64, exp.fileBase); else toast("There is no chart to export yet."); },
      "focus-search": () => search.focus(), "toggle-dark-mode": toggleTheme,
      "view-organism": () => go({ view: "organism", taxonId: null }, true), "view-gene": () => go({ view: "gene", geneId: null }, true),
      "view-drug-class": () => go({ view: "drug-class", classId: null }, true), "view-overview": () => go({ view: "overview" }, true),
      "history-back": goBack, "history-forward": goForward, about: () => go({ view: "about" }, true),
    };
    for (const action of MENU_ACTIONS) document.addEventListener(`${MENU_EVENT_PREFIX}${action}`, actions[action]);

    drawBanner();
    performance.mark("rs-shell-ready");
    api.mark("rs-shell-ready");
    go({ view: "overview" }, true);
  }

  await boot();
}
