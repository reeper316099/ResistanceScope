// The only way the page talks to Go. In the real app the calls go through the Wails bindings
// (window.go.shell.Api); in the headless test server the same calls go to POST /api/<Method>.
const bound = () => window.go?.shell?.Api;

/** Calls one Go API method; rejects with an Error whose message is safe to show. */
export async function call(method, ...args) {
  const b = bound();
  if (b) {
    try { return await b[method](...args); }
    catch (e) { throw new Error(typeof e === "string" ? e : e?.message ?? "Request failed"); }
  }
  const res = await fetch(`/api/${method}`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(args) });
  const body = await res.json().catch(() => ({ error: "Unreadable response" }));
  if (!res.ok) throw new Error(body.error ?? `HTTP ${res.status}`);
  return body;
}

export const api = {
  appInfo: () => call("AppInfo"),
  manifest: () => call("Manifest"),
  index: () => call("Index"),
  search: (query, limit = 20, kinds = []) => call("Search", query, limit, kinds),
  overview: (scope, colSort, rowSort, colLimit) => call("Overview", scope, colSort, rowSort, colLimit),
  exportOverviewCsv: (scope, colSort, rowSort, colLimit) => call("ExportOverviewCSV", scope, colSort, rowSort, colLimit),
  compare: (aId, bId, scope) => call("Compare", aId, bId, scope),
  exportCompareCsv: (aId, bId, scope) => call("ExportCompareCSV", aId, bId, scope),
  about: () => call("About"),
  organismList: () => call("OrganismList"),
  organismView: (id, scope, source, classId, text) => call("OrganismView", id, scope, source, classId, text),
  exportGenesCsv: (id, scope, source, classId, text) => call("ExportGenesCSV", id, scope, source, classId, text),
  organismTrend: (id, geneIds) => call("OrganismTrend", id, geneIds),
  organismMap: (id, scope, mode, geneId) => call("OrganismMap", id, scope, mode, geneId),
  worldMap: () => call("WorldMap"),
  geneList: (scope) => call("GeneList", scope),
  geneView: (geneId) => call("GeneView", geneId),
  exportGeneCsv: (geneId) => call("ExportGeneCSV", geneId),
  geneMap: (geneId, organismId, mode) => call("GeneMap", geneId, organismId, mode),
  drugClassList: () => call("DrugClassList"),
  drugClassView: (classId, scope) => call("DrugClassView", classId, scope),
  exportDrugClassCsv: (classId, scope, kind) => call("ExportDrugClassCSV", classId, scope, kind),
  drugClassTrend: (classId, organismId, scope) => call("DrugClassTrend", classId, organismId, scope),
  saveFile: (request) => call("SaveFile", request),
  openExternal: (url) => call("OpenExternal", url),
  mark: (name) => call("Mark", name, Date.now()).catch(() => {}),
};
