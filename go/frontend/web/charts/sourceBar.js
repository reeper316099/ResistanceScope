// Stacked bar of isolation sources plus filter chips (a source with too few isolates cannot be selected).
import { LINE_COLORS } from "../colors.js";
import { h, setStyle } from "../dom.js";
import { formatCount, formatPercent, isShown } from "../format.js";
import { themeColors } from "../theme.js";

const ORDER = ["clinical", "food", "environmental", "animal"];
const sourceColor = (source, fallback) => { const i = ORDER.indexOf(source); return i >= 0 ? LINE_COLORS[i] : fallback; };

/** `shares` come from Go: [{source, label, estimate}]. */
export function createSourceBreakdown(shares, options) {
  const colors = themeColors();
  const total = shares.reduce((s, r) => s + r.estimate.k, 0);
  const bar = h("div", { class: "stack", role: "img", "aria-label": `Isolation sources: ${shares.map((r) => `${r.label} ${formatCount(r.estimate.k)}`).join(", ")}` });
  for (const r of shares) {
    const share = total > 0 ? r.estimate.k / total : 0;
    const seg = h("div", { class: "stack-seg", title: `${r.label}: ${formatCount(r.estimate.k)} isolates (${formatPercent(share)})` },
      share >= 0.1 ? `${r.label.split(" ")[0]} ${formatPercent(share)}` : "");
    setStyle(seg, { "flex-grow": String(Math.max(r.estimate.k, 1)), background: sourceColor(r.source, colors.nodata) });
    bar.append(seg);
  }
  const chip = (label, active, disabled, onClick, title) => h("button", { class: `chip${active ? " active" : ""}`, type: "button", "aria-pressed": String(active), disabled, title, onclick: onClick }, label);
  const chips = h("div", { class: "chips", role: "group", "aria-label": "Filter by isolation source" },
    chip("All sources", options.selected === "", false, () => options.onSelect(""), "Use every isolate"),
    ...shares.map((r) => chip(`${r.label} (${formatCount(r.estimate.k)})`, options.selected === r.source, !isShown(r.estimate) || r.source === "other", () => options.onSelect(r.source),
      r.source === "other" ? "'Other / unknown' is a catch-all and cannot be used as a filter" : isShown(r.estimate) ? "Only isolates from this source" : "Too few isolates to filter by this source")));
  return h("div", { class: "source-breakdown" }, bar, chips);
}
