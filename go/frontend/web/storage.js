// Small typed storage on top of localStorage (kept in the web view's own data folder). Every value is
// checked on read; a corrupted entry is discarded and the default is used.
export function typedEntry(key, valid, fallback) {
  return {
    get() {
      try {
        const raw = localStorage.getItem(key);
        if (raw === null) return fallback;
        const parsed = JSON.parse(raw);
        if (valid(parsed)) return parsed;
        localStorage.removeItem(key);
      } catch { /* unavailable or invalid JSON: use the default */ }
      return fallback;
    },
    set(value) { try { localStorage.setItem(key, JSON.stringify(value)); } catch { /* preferences are a convenience */ } },
  };
}
export const DEFAULT_PREFS = { theme: null, scope: "core" };
export const validPrefs = (p) => p && typeof p === "object" && (p.theme === null || p.theme === "light" || p.theme === "dark") && (p.scope === "core" || p.scope === "all");
const KINDS = ["organism", "gene", "drug-class"];
export const validRecents = (r) => Array.isArray(r) && r.length <= 8 && r.every((x) => x && KINDS.includes(x.kind) && typeof x.id === "string" && x.id && typeof x.label === "string" && x.label);
export const addRecent = (list, item) => [item, ...list.filter((r) => !(r.kind === item.kind && r.id === item.id))].slice(0, 8);
