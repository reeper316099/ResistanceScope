// Light/dark theme helpers and access to the CSS colour tokens (charts read them so they match the theme).
export const systemTheme = () => (window.matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light");
export const currentTheme = () => (document.documentElement.dataset.theme === "dark" ? "dark" : "light");
export const applyTheme = (theme) => { document.documentElement.dataset.theme = theme; };
const cssVar = (name) => getComputedStyle(document.documentElement).getPropertyValue(name).trim();

/** The current theme's colours as concrete values (needed for SVG drawing and PNG export). */
export function themeColors() {
  return { text: cssVar("--text"), muted: cssVar("--text-muted"), border: cssVar("--border"), surface: cssVar("--surface"),
    surface2: cssVar("--surface-2"), primary: cssVar("--accent-teal"), accent: cssVar("--accent"), nodata: cssVar("--nodata") };
}
