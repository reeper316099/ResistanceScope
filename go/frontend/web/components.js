// Small shared UI pieces: estimate cells, badges, "what this shows" boxes, export buttons, selects.
import { h } from "./dom.js";
import { formatCount, formatPercent, isShown } from "./format.js";

export const lowBadge = (n) => h("span", { class: "badge badge-low", title: `Fewer than ${n} isolates: treat with caution` }, "low n");

/** A prevalence cell: percent, 95% CI, "k of n" and a low-confidence badge; hidden estimates show no percentage. */
export function estimateCell(e, lowConfidenceN) {
  if (!isShown(e)) return h("span", { class: "muted", title: "Too few isolates to show a percentage" }, `n = ${formatCount(e.n)}: not enough data`);
  return h("span", { class: "est" }, h("strong", { class: "pct" }, formatPercent(e.p)), " ",
    h("span", { class: "ci" }, `(${formatPercent(e.ci[0])}–${formatPercent(e.ci[1])})`), " ",
    h("span", { class: "kn" }, `${formatCount(e.k)} / ${formatCount(e.n)}`), e.flag === "low" ? lowBadge(lowConfidenceN) : null);
}

/** The "What this shows" box under a chart; its text is built by Go from computed numbers only. */
export function whatThisShows(text) {
  const paragraphs = Array.isArray(text) ? text : [text];
  return h("div", { class: "what" }, h("strong", null, "What this shows"), ...paragraphs.map((p) => h("p", null, p)));
}

export const filterNote = (text) => h("p", { class: "filter-note" }, text);

export const actionButton = (label, onClick, title) => h("button", { class: "btn btn-small", type: "button", title: title ?? label, onclick: onClick }, label);

let selectCounter = 0;
export function selectField(label, options, value, onChange) {
  const id = `sel-${++selectCounter}`;
  const select = h("select", { id, onchange: (e) => onChange(e.target.value) },
    ...options.map((o) => h("option", { value: o.value, selected: o.value === value }, o.label)));
  return h("div", { class: "field" }, h("label", { for: id }, label), select);
}

/** A CSV button; getExport returns a promise of {fileBase, text} (built by Go) or null. */
export const csvButton = (ctx, getExport) => actionButton("CSV", () => ctx.exportCsv(getExport), "Export this table as CSV");
export const pngButton = (ctx, getBase64, fileBase) => actionButton("PNG", () => ctx.exportPng(getBase64, fileBase), "Export this chart as a PNG image");
