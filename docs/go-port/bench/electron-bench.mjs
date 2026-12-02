// Baseline benchmark of the packaged Electron app (the JavaScript version).
// Usage: node electron-bench.mjs <path-to-ResistanceScope-binary> [runs]
// It starts the app in background mode (no window focus), attaches over the Chromium debugging port, and reads the
// performance marks the app sets (rs-shell-ready, rs-overview-ready, rs-organism-ready). Times are measured from the moment
// the process was started, so they include Electron's own start-up. It also sums the resident memory of the process tree.
import { spawn, execFileSync } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const { chromium } = require(join(process.cwd(), "node_modules", "playwright-core"));
const exe = process.argv[2];
const runs = Number(process.argv[3] ?? 7);
if (!exe) throw new Error("usage: node electron-bench.mjs <binary> [runs]");

const freePort = () =>
  new Promise((resolve) => {
    const s = createServer();
    s.listen(0, "127.0.0.1", () => {
      const p = s.address().port;
      s.close(() => resolve(p));
    });
  });
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const median = (a) => [...a].sort((x, y) => x - y)[Math.floor(a.length / 2)];

/** Resident memory (MB) of a process and all its descendants. */
function treeRssMb(rootPid) {
  const rows = execFileSync("ps", ["-axo", "pid=,ppid=,rss="], { encoding: "utf-8" })
    .trim()
    .split("\n")
    .map((l) => l.trim().split(/\s+/).map(Number));
  const kids = new Map();
  for (const [pid, ppid, rss] of rows) {
    if (!kids.has(ppid)) kids.set(ppid, []);
    kids.get(ppid).push([pid, rss]);
  }
  let total = rows.find((r) => r[0] === rootPid)?.[2] ?? 0,
    count = 1;
  const walk = (pid) => {
    for (const [kid, rss] of kids.get(pid) ?? []) {
      total += rss;
      count++;
      walk(kid);
    }
  };
  walk(rootPid);
  return { mb: total / 1024, processes: count };
}

const results = [];
for (let i = 0; i < runs; i++) {
  const port = await freePort();
  const profile = mkdtempSync(join(tmpdir(), "rs-bench-"));
  const spawnEpoch = Date.now();
  const child = spawn(exe, [`--remote-debugging-port=${port}`, `--user-data-dir=${profile}`], {
    env: { ...process.env, RS_BACKGROUND: "1" },
    stdio: "ignore",
  });
  let browser = null;
  while (!browser) {
    try {
      browser = await chromium.connectOverCDP(`http://127.0.0.1:${port}`);
    } catch {
      await sleep(20);
    }
  }
  const page =
    browser.contexts()[0].pages()[0] ?? (await browser.contexts()[0].waitForEvent("page"));
  await page.waitForFunction(
    () => performance.getEntriesByName("rs-overview-ready").length > 0,
    null,
    { polling: 20, timeout: 60000 },
  );
  const marks = await page.evaluate(() => ({
    origin: performance.timeOrigin,
    shell: performance.getEntriesByName("rs-shell-ready")[0].startTime,
    overview: performance.getEntriesByName("rs-overview-ready")[0].startTime,
  }));
  await sleep(1500); // let start-up settle before sampling memory
  const memOverview = treeRssMb(child.pid);
  // Switch to the organism view and time it inside the page (data load + validate + compute + render).
  const switchMs = await page.evaluate(async () => {
    const t0 = performance.now();
    document.dispatchEvent(new Event("rs:menu:view-organism"));
    await new Promise((res) => {
      const tick = () =>
        performance.getEntriesByName("rs-organism-ready").some((m) => m.startTime >= t0)
          ? res()
          : requestAnimationFrame(tick);
      tick();
    });
    return performance.getEntriesByName("rs-organism-ready").at(-1).startTime - t0;
  });
  await sleep(1500);
  const memOrganism = treeRssMb(child.pid);
  results.push({
    run: i + 1,
    shellMs: marks.origin + marks.shell - spawnEpoch,
    overviewMs: marks.origin + marks.overview - spawnEpoch,
    organismSwitchMs: switchMs,
    rssOverviewMb: memOverview.mb,
    rssOrganismMb: memOrganism.mb,
    processes: memOrganism.processes,
  });
  await browser.close().catch(() => undefined);
  child.kill();
  await sleep(1500);
  rmSync(profile, { recursive: true, force: true, maxRetries: 10, retryDelay: 300 });
}
const warm = results.slice(1); // run 1 also pays the operating system's cold-cache cost
const summary = {
  runs: results,
  firstRunOverviewMs: results[0].overviewMs,
  median: {
    shellMs: median(warm.map((r) => r.shellMs)),
    overviewMs: median(warm.map((r) => r.overviewMs)),
    organismSwitchMs: median(warm.map((r) => r.organismSwitchMs)),
    rssOverviewMb: median(warm.map((r) => r.rssOverviewMb)),
    rssOrganismMb: median(warm.map((r) => r.rssOrganismMb)),
    processes: median(warm.map((r) => r.processes)),
  },
};
console.log(JSON.stringify(summary, null, 2));
