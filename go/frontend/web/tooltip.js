// One shared tooltip element, positioned next to the pointer.
import { h, setStyle } from "./dom.js";

let tip = null;
const element = () => {
  if (!tip) { tip = h("div", { class: "tooltip", role: "tooltip", hidden: true }); document.body.append(tip); }
  return tip;
};

export function showTooltip(lines, clientX, clientY) {
  const node = element();
  node.replaceChildren(...lines.map((line, i) => h("div", { class: i === 0 ? "tooltip-title" : "tooltip-line" }, line)));
  node.hidden = false;
  const { width, height } = node.getBoundingClientRect();
  const x = Math.min(clientX + 14, window.innerWidth - width - 8);
  const y = clientY + 18 + height > window.innerHeight ? clientY - height - 12 : clientY + 18;
  setStyle(node, { left: `${Math.max(8, x)}px`, top: `${Math.max(8, y)}px` });
}
export function hideTooltip() { if (tip) tip.hidden = true; }
