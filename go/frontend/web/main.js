// Entry point: link guard and menu bridge first, then the application controller.
import { api } from "./api.js";
import { startApp } from "./app.js";
import { installLinkGuard, installMenuBridge } from "./bridge.js";
import { toast } from "./toast.js";

installMenuBridge();
installLinkGuard((_href, r) => { if (!r.ok) toast(`Link blocked: ${r.message}`, "error"); });
const root = document.getElementById("app");
if (!root) throw new Error("Missing #app element in index.html");
await startApp(root);

// Built-in self-check, no network involved. The result only reaches the benchmark and smoke-test log
// (api.mark does nothing in normal use): the data loaded through the Go bindings, and the strict
// content-security policy stopped inline script and eval in the real web view.
(function selfCheck() {
  api.mark(document.querySelector(".app") ? "rs-data-ok" : "rs-data-FAILED");
  const s = document.createElement("script");
  s.textContent = "window.__rsInline = 1";
  document.head.append(s);
  s.remove();
  let evalBlocked = false;
  try { (0, eval)("1"); } catch { evalBlocked = true; }
  api.mark(window.__rsInline === 1 ? "rs-csp-inline-RAN" : "rs-csp-inline-blocked");
  api.mark(evalBlocked ? "rs-csp-eval-blocked" : "rs-csp-eval-RAN");
})();
