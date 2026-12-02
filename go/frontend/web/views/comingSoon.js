// Placeholder for views that are still being ported to Go (organism, gene, drug class).
import { h } from "../dom.js";

export function createComingSoonView(title, ctx) {
  return {
    element: h("div", { class: "view" }, h("div", { class: "view-head" }, h("h1", null, title)),
      h("p", { class: "state state-empty", id: "coming-soon" }, `The ${title.toLowerCase()} has not been ported to the Go edition yet. `,
        h("button", { class: "link-button", type: "button", onclick: () => ctx.navigate({ view: "overview" }) }, "Open the Overview"))),
    dispose: () => undefined,
  };
}
