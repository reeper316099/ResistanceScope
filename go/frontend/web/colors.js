// Colour scales (viridis-style, colour-blind safe). Colour is never the only signal: the UI also uses
// hatching, labels and numbers.
export const SEQUENTIAL_COLORS = ["#440154", "#443983", "#31688e", "#21918c", "#35b779", "#90d743", "#fde725"];
export const PREVALENCE_EDGES = [0, 0.01, 0.05, 0.1, 0.25, 0.5, 0.75];
export const PREVALENCE_BINS = [
  { color: SEQUENTIAL_COLORS[0], label: "<1%" }, { color: SEQUENTIAL_COLORS[1], label: "1–5%" },
  { color: SEQUENTIAL_COLORS[2], label: "5–10%" }, { color: SEQUENTIAL_COLORS[3], label: "10–25%" },
  { color: SEQUENTIAL_COLORS[4], label: "25–50%" }, { color: SEQUENTIAL_COLORS[5], label: "50–75%" },
  { color: SEQUENTIAL_COLORS[6], label: "≥75%" },
];
export const LINE_COLORS = ["#0072B2", "#D55E00", "#009E73", "#CC79A7", "#E69F00"];

export function binIndex(value, edges) {
  let index = -1;
  edges.forEach((edge, i) => { if (value >= edge) index = i; });
  return index;
}

/** Colour for a prevalence estimate, or null when hidden (no colour may be shown). */
export function prevalenceColor(e) {
  if (e.flag === "hidden") return null;
  return PREVALENCE_BINS[Math.max(0, binIndex(e.p, PREVALENCE_EDGES))].color;
}

function luminance(hex) {
  const channel = (i) => {
    const c = parseInt(hex.slice(1 + 2 * i, 3 + 2 * i), 16) / 255;
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  };
  return 0.2126 * channel(0) + 0.7152 * channel(1) + 0.0722 * channel(2);
}
function contrastRatio(a, b) {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
}
export function readableTextColor(background) {
  return contrastRatio(background, "#ffffff") >= contrastRatio(background, "#111111") ? "#ffffff" : "#111111";
}
