// Turns native menu actions (sent by Go as a Wails event) into plain DOM events, but only for the
// fixed list of known actions. Also routes link clicks: external links go through the Go allowlist and
// are never followed by the web view itself.
import { api } from "./api.js";

export const MENU_ACTIONS = [
  "export-csv", "export-png", "focus-search", "toggle-dark-mode", "view-organism", "view-gene",
  "view-drug-class", "view-overview", "history-back", "history-forward", "about",
];
export const MENU_EVENT_PREFIX = "rs:menu:";

export function installMenuBridge() {
  window.runtime?.EventsOn?.("rs:menu", (action) => {
    if (typeof action === "string" && MENU_ACTIONS.includes(action)) {
      document.dispatchEvent(new Event(MENU_EVENT_PREFIX + action));
    }
  });
}

export function installLinkGuard(onResult) {
  window.open = () => null; // no new windows, ever
  const handle = (event) => {
    const a = event.target instanceof Element ? event.target.closest("a[href]") : null;
    if (!a) return;
    const href = a.getAttribute("href") ?? "";
    if (href.startsWith("#") || href.startsWith("/") || href.startsWith("./")) return; // in-app routes
    event.preventDefault(); // never let the web view navigate away
    if (event.type === "click" || event.type === "auxclick") {
      api.openExternal(href).then((r) => onResult?.(href, r));
    }
  };
  document.addEventListener("click", handle, true);
  document.addEventListener("auxclick", handle, true);
}
