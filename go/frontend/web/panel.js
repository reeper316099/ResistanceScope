// Cards with a title and an actions area, plus the loading / empty / error states every panel shares.
import { h } from "./dom.js";

export function createPanel(title, options = {}) {
  const actions = h("div", { class: "card-actions" });
  const body = h("div", { class: "card-body" });
  const head = h("div", { class: "card-head" },
    h("div", null, h("h2", null, title), options.subtitle ? h("p", { class: "card-sub" }, options.subtitle) : null), actions);
  const root = h("section", { class: `card ${options.className ?? ""}`.trim(), "aria-label": title }, head, body);
  return { root, body, setActions(items) { actions.replaceChildren(...items.filter((i) => i)); } };
}

const skeleton = () => h("div", { class: "skeleton", role: "status", "aria-label": "Loading" },
  h("div", { class: "skeleton-line wide" }), h("div", { class: "skeleton-line" }), h("div", { class: "skeleton-line short" }));

/** Draws a panel state: {status: "loading"|"ready"|"empty"|"insufficient"|"error", ...}. */
export function renderState(body, state, renderReady) {
  switch (state.status) {
    case "loading": body.replaceChildren(skeleton()); return;
    case "ready": body.replaceChildren(renderReady(state.data)); return;
    case "empty": body.replaceChildren(h("p", { class: "state state-empty" }, state.message)); return;
    case "insufficient":
      body.replaceChildren(h("p", { class: "state state-insufficient" }, h("strong", null, "Not enough data. "), state.message)); return;
    case "error":
      body.replaceChildren(h("div", { class: "state state-error", role: "alert" }, h("p", null, state.message),
        h("button", { class: "btn", type: "button", onclick: state.retry }, "Try again")));
  }
}
