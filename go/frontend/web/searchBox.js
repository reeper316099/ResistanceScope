// Global search: an accessible combobox (arrow keys, Enter, Escape). The matching itself happens in Go.
import { api } from "./api.js";
import { h } from "./dom.js";

const KIND_LABEL = { organism: "Organism", gene: "Gene", "drug-class": "Drug class" };

export function createSearchBox(onPick) {
  const input = h("input", {
    id: "global-search", type: "search", role: "combobox", placeholder: "Search organisms, genes, drug classes… (Ctrl/Cmd+K)",
    "aria-label": "Search organisms, genes and drug classes", "aria-autocomplete": "list", "aria-expanded": "false",
    "aria-controls": "search-results", autocomplete: "off", spellcheck: "false",
  });
  const list = h("ul", { id: "search-results", class: "search-results", role: "listbox", hidden: true });
  const wrap = h("div", { class: "search" }, input, list);
  let results = [];
  let active = -1;
  let ticket = 0; // ignore answers that arrive after a newer keystroke

  const close = () => { list.hidden = true; input.setAttribute("aria-expanded", "false"); input.removeAttribute("aria-activedescendant"); active = -1; };
  const setActive = (index) => {
    active = index;
    list.querySelectorAll("li").forEach((li, i) => {
      li.setAttribute("aria-selected", String(i === index));
      li.classList.toggle("active", i === index);
      if (i === index) input.setAttribute("aria-activedescendant", li.id);
    });
  };
  const pick = (r) => { if (!r) return; input.value = ""; close(); onPick(r); };

  const render = async () => {
    const mine = ++ticket;
    const text = input.value;
    results = text.trim() === "" ? [] : await api.search(text, 12).catch(() => []);
    if (mine !== ticket) return;
    list.replaceChildren(...(results.length === 0
      ? [h("li", { class: "search-empty", role: "presentation" }, text.trim() === "" ? "Type to search" : "No matches")]
      : results.map((r, i) => h("li", { id: `search-opt-${i}`, role: "option", "aria-selected": "false",
          onmousedown: (event) => { event.preventDefault(); pick(r); } },
          h("span", { class: `kind kind-${r.kind}` }, KIND_LABEL[r.kind]), " ", h("strong", null, r.label), " ", h("span", { class: "muted small" }, r.detail)))));
    const open = text.trim() !== "";
    list.hidden = !open;
    input.setAttribute("aria-expanded", String(open));
    active = -1;
  };

  input.addEventListener("input", () => { void render(); });
  input.addEventListener("blur", () => window.setTimeout(close, 120));
  input.addEventListener("keydown", (event) => {
    if (event.key === "ArrowDown" && results.length > 0) { event.preventDefault(); setActive((active + 1) % results.length); }
    else if (event.key === "ArrowUp" && results.length > 0) { event.preventDefault(); setActive((active - 1 + results.length) % results.length); }
    else if (event.key === "Enter") { event.preventDefault(); pick(results[active >= 0 ? active : 0]); }
    else if (event.key === "Escape") { ticket++; input.value = ""; close(); input.blur(); }
  });
  return { element: wrap, focus: () => { input.focus(); input.select(); } };
}
