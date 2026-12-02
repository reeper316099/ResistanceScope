// Back/forward navigation history, independent of the DOM (mirrors core/history.go).
export class NavigationHistory {
  #entries = [];
  #position = -1;
  #same;
  constructor(same) { this.#same = same; }
  get current() { return this.#entries[this.#position]; }
  get canGoBack() { return this.#position > 0; }
  get canGoForward() { return this.#position < this.#entries.length - 1; }
  push(entry) {
    const cur = this.current;
    if (cur !== undefined && this.#same(cur, entry)) return;
    this.#entries = [...this.#entries.slice(0, this.#position + 1), entry];
    this.#position = this.#entries.length - 1;
  }
  back() { if (!this.canGoBack) return undefined; this.#position -= 1; return this.current; }
  forward() { if (!this.canGoForward) return undefined; this.#position += 1; return this.current; }
}
