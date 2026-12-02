// Phase 2 shell page: proves the Go API, the security rules and the menu bridge end to end.
// Real views arrive in Phase 3. Only textContent is used to put data on the page (never innerHTML).
import { api } from "./api.js";
import { MENU_EVENT_PREFIX, installLinkGuard, installMenuBridge } from "./bridge.js";

const $ = (tag, props = {}, ...kids) => {
  const el = Object.assign(document.createElement(tag), props);
  el.append(...kids);
  return el;
};

const root = document.getElementById("app");
const status = $("p", { id: "status", role: "status" });
const dataCard = $("section", { id: "data", className: "card" }, $("h2", {}, "Data"), $("p", {}, "Loading…"));
const results = $("ul", { id: "results", className: "results" });
const searchBox = $("input", { id: "search", type: "search", placeholder: "Search organisms, genes, drug classes", autocomplete: "off" });
const exportBtn = $("button", { id: "export", type: "button" }, "Export results as CSV");
const infoLine = $("p", { id: "info", className: "muted" });
const link = $("a", { id: "github", href: "https://github.com/reeper316099/ResistanceScope" }, "GitHub repository");
let lastHits = [];

root.append(
  $("header", {}, $("h1", {}, "ResistanceScope"), $("p", { className: "muted" }, "Go edition: shell preview (Phase 2)")),
  $("main", {}, dataCard,
    $("section", { className: "card" }, $("h2", {}, "Search"), searchBox, results, exportBtn),
    $("section", { className: "card" }, $("h2", {}, "Links"), link, status)),
  $("footer", {}, infoLine,
    $("p", { className: "muted" }, "Educational use only. Counts are isolates in public databases, not real prevalence; a gene is not proof of resistance.")),
);

function setStatus(text) { status.textContent = text; }

installMenuBridge();
installLinkGuard((href, r) => setStatus(r.ok ? `Opened ${href}` : `Blocked: ${r.message}`));
document.addEventListener(MENU_EVENT_PREFIX + "focus-search", () => searchBox.focus());
document.addEventListener(MENU_EVENT_PREFIX + "toggle-dark-mode", () => {
  const html = document.documentElement;
  html.dataset.theme = html.dataset.theme === "dark" ? "light" : "dark";
});
document.addEventListener(MENU_EVENT_PREFIX + "export-csv", () => exportBtn.click());

performance.mark("rs-shell-ready");
api.mark("rs-shell-ready");

async function loadData() {
  try {
    const [m, info] = await Promise.all([api.manifest(), api.appInfo()]);
    dataCard.replaceChildren($("h2", {}, "Data"),
      $("p", { id: "data-version" }, `Data version ${m.dataVersion}, built ${m.builtAt}`),
      $("p", { id: "data-counts" }, `${m.counts.organisms} organisms, ${m.counts.genes} genes, ${m.counts.drugClasses} drug classes, ${m.counts.isolates.toLocaleString("en-US")} isolates`));
    infoLine.textContent = `${info.name} ${info.version}, ${info.runtime}, Go ${info.goVersion}, ${info.platform}`;
    api.mark("rs-data-ok");
  } catch (e) {
    api.mark("rs-data-FAILED");
    dataCard.replaceChildren($("h2", {}, "Data"), $("p", { id: "data-error", className: "error" }, `Could not load the data: ${e.message}`));
  }
}

let timer;
searchBox.addEventListener("input", () => {
  clearTimeout(timer);
  timer = setTimeout(async () => {
    try {
      lastHits = await api.search(searchBox.value, 10);
      results.replaceChildren(...lastHits.map((h) => $("li", {}, `${h.label} `, $("span", { className: "muted" }, `${h.kind}, ${h.detail}`))));
    } catch (e) { setStatus(`Search failed: ${e.message}`); }
  }, 120);
});

exportBtn.addEventListener("click", async () => {
  const q = (s) => `"${String(s).replaceAll('"', '""')}"`;
  const text = ["kind,id,label", ...lastHits.map((h) => [h.kind, h.id, h.label].map(q).join(","))].join("\r\n") + "\r\n";
  const r = await api.saveFile({ kind: "csv", suggestedName: "search-results.csv", text, dataBase64: "" });
  setStatus(r.ok ? `Saved ${r.path}` : `Not saved: ${r.message}`);
});

await loadData();
performance.mark("rs-data-ready");

// Built-in self-check, no network involved: the strict CSP must stop inline script and eval in the real
// web view. The result is only reported to the benchmark/test log (Mark does nothing in normal use).
(function cspSelfCheck() {
  const s = document.createElement("script");
  s.textContent = "window.__rsInline = 1";
  document.head.append(s);
  s.remove();
  let evalBlocked = false;
  try { (0, eval)("1"); } catch { evalBlocked = true; }
  api.mark(window.__rsInline === 1 ? "rs-csp-inline-RAN" : "rs-csp-inline-blocked");
  api.mark(evalBlocked ? "rs-csp-eval-blocked" : "rs-csp-eval-RAN");
})();
