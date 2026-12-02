// Sortable table with keyboard-selectable rows. Headers are buttons with aria-sort; long lists are paged.
import { h } from "./dom.js";

export function createTable(options) {
  let sort = { ...options.defaultSort };
  let selected = null;
  let visible = options.pageSize ?? 50;
  const wrap = h("div", { class: "table-scroll" });

  const sorted = () => {
    const column = options.columns.find((c) => c.id === sort.id) ?? options.columns[0];
    if (!column) return options.rows;
    const factor = sort.dir === "asc" ? 1 : -1;
    return [...options.rows].sort((a, b) => {
      const x = column.sortValue(a), y = column.sortValue(b);
      return (typeof x === "number" && typeof y === "number" ? x - y : String(x).localeCompare(String(y))) * factor;
    });
  };

  const draw = () => {
    if (options.rows.length === 0) { wrap.replaceChildren(h("p", { class: "state state-empty" }, options.emptyMessage)); return; }
    const rows = sorted();
    const head = h("tr", null, ...options.columns.map((c) => h("th", {
      scope: "col", class: c.numeric ? "num" : "", title: c.title ?? "",
      "aria-sort": sort.id === c.id ? (sort.dir === "asc" ? "ascending" : "descending") : "none",
    }, h("button", { class: "sort-button", type: "button", onclick: () => {
      sort = { id: c.id, dir: sort.id === c.id && sort.dir === "desc" ? "asc" : "desc" };
      options.onSortChange?.(sort);
      draw();
    } }, c.header, h("span", { "aria-hidden": "true" }, sort.id === c.id ? (sort.dir === "asc" ? " ▲" : " ▼") : "")))));
    const body = h("tbody", null, ...rows.slice(0, visible).map((row) => {
      const id = options.rowId(row);
      return h("tr", {
        class: id === selected ? "selected" : "", "data-row": id, tabindex: options.onRowClick ? 0 : null,
        "aria-selected": options.onRowClick ? String(id === selected) : null,
        onclick: () => options.onRowClick?.(row),
        onkeydown: (event) => {
          if (options.onRowClick && (event.key === "Enter" || event.key === " ")) { event.preventDefault(); options.onRowClick(row); }
        },
      }, ...options.columns.map((c) => h("td", { class: c.numeric ? "num" : "" }, c.cell(row))));
    }));
    const more = rows.length > visible
      ? h("button", { class: "btn", type: "button", onclick: () => { visible += 100; draw(); } }, `Show more (${rows.length - visible} hidden)`) : null;
    wrap.replaceChildren(h("table", { class: "data-table" }, h("caption", null, options.caption), h("thead", null, head), body), ...(more ? [more] : []));
  };
  draw();

  return {
    element: wrap,
    setSelected(id) {
      selected = id;
      wrap.querySelectorAll("tbody tr").forEach((tr) => {
        const on = tr.getAttribute("data-row") === id;
        tr.classList.toggle("selected", on);
        if (options.onRowClick) tr.setAttribute("aria-selected", String(on));
      });
    },
    sortedRows: sorted,
  };
}
