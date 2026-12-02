// Tiny DOM helpers. Text always goes in as textContent (never innerHTML), so data can never inject markup,
// and "style" attributes are refused because the Content-Security-Policy blocks them (use CSS classes or setStyle).

function applyAttrs(node, attrs) {
  for (const [key, value] of Object.entries(attrs)) {
    if (value === null || value === undefined || value === false) continue;
    if (key === "style") throw new Error("Do not set a style attribute (blocked by CSP); use a class or setStyle().");
    if (typeof value === "function") node.addEventListener(key.replace(/^on/, "").toLowerCase(), value);
    else node.setAttribute(key, value === true ? "" : String(value));
  }
}

function appendChildren(node, children) {
  for (const child of children) {
    if (child === null || child === undefined || child === false) continue;
    node.append(child);
  }
}

/** Creates an HTML element: h("button", { class: "btn", onclick }, "Label"). */
export function h(tag, attrs, ...children) {
  const node = document.createElement(tag);
  if (attrs) applyAttrs(node, attrs);
  appendChildren(node, children);
  return node;
}

const SVG_NS = "http://www.w3.org/2000/svg";

/** Creates an SVG element (presentation attributes only, so exported PNGs keep their look). */
export function svg(tag, attrs, ...children) {
  const node = document.createElementNS(SVG_NS, tag);
  if (attrs) applyAttrs(node, attrs);
  appendChildren(node, children);
  return node;
}

/** Sets CSS properties through the CSS object model (allowed by CSP, unlike style attributes). */
export function setStyle(node, styles) {
  for (const [name, value] of Object.entries(styles)) node.style.setProperty(name, value);
}

export function setChildren(node, ...children) {
  node.replaceChildren();
  appendChildren(node, children);
}

/** A link to an external page. The global link guard (bridge.js) hands it to the Go allowlist; the page never navigates. */
export function externalLink(url, text) {
  return h("a", { href: url, class: "ext-link", rel: "noreferrer" }, text);
}

/** Removes all children of a node. */
export function clear(node) {
  node.replaceChildren();
}
