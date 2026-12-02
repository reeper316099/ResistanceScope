// Entry point: link guard and menu bridge first, then the application controller.
import { startApp } from "./app.js";
import { installLinkGuard, installMenuBridge } from "./bridge.js";
import { toast } from "./toast.js";

installMenuBridge();
installLinkGuard((_href, r) => { if (!r.ok) toast(`Link blocked: ${r.message}`, "error"); });
const root = document.getElementById("app");
if (!root) throw new Error("Missing #app element in index.html");
await startApp(root);
