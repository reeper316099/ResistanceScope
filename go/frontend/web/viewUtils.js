// Helpers shared by the views.
import { h, setStyle } from "./dom.js";

/** A horizontal meter (e.g. data coverage): a filled bar plus a text label, so the number is always readable. */
export function meter(label, fraction, detail) {
  const fill = h("div", { class: "meter-fill" });
  setStyle(fill, { width: `${Math.round(Math.max(0, Math.min(1, fraction)) * 100)}%` });
  return h("div", { class: "meter-row" },
    h("div", { class: "meter-label" }, h("span", null, label), h("span", { class: "muted" }, detail)),
    h("div", { class: "meter", role: "meter", "aria-label": label, "aria-valuemin": 0, "aria-valuemax": 100, "aria-valuenow": Math.round(fraction * 100) }, fill));
}
