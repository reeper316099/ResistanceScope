// The only way the page talks to Go. In the real app the calls go through the Wails bindings
// (window.go.shell.Api); in the headless test server the same calls go to POST /api/<Method>.
const bound = () => window.go?.shell?.Api;

/** Calls one Go API method; rejects with an Error whose message is safe to show. */
export async function call(method, ...args) {
  const b = bound();
  try {
    if (b) return await b[method](...args);
  } catch (e) {
    throw new Error(typeof e === "string" ? e : e?.message ?? "Request failed");
  }
  const res = await fetch(`/api/${method}`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(args),
  });
  const body = await res.json().catch(() => ({ error: "Unreadable response" }));
  if (!res.ok) throw new Error(body.error ?? `HTTP ${res.status}`);
  return body;
}

export const api = {
  appInfo: () => call("AppInfo"),
  manifest: () => call("Manifest"),
  index: () => call("Index"),
  organism: (taxonId) => call("Organism", taxonId),
  allOrganisms: () => call("AllOrganisms"),
  search: (query, limit = 20, kinds = []) => call("Search", query, limit, kinds),
  saveFile: (request) => call("SaveFile", request),
  openExternal: (url) => call("OpenExternal", url),
  mark: (name) => call("Mark", name, Date.now()).catch(() => {}),
};
