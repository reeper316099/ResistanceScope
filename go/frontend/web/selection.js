// Shared selection ("selection sync"): choosing a gene or country in one chart highlights it in the others.
export class SelectionStore {
  #state = { geneId: null, country: null };
  #listeners = new Set();
  get value() { return this.#state; }
  set(patch) {
    const next = { ...this.#state, ...patch };
    if (next.geneId === this.#state.geneId && next.country === this.#state.country) return;
    this.#state = next;
    for (const l of this.#listeners) l(next);
  }
  clear() { this.set({ geneId: null, country: null }); }
  subscribe(listener) { this.#listeners.add(listener); return () => this.#listeners.delete(listener); }
}
