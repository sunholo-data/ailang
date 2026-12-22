// Runs the simulation off the page's thread.
importScripts('/wasm/wasm_exec.js', 'life_core.js');

let W = 96, H = 64, words = '', gen = 0, running = false, delay = 60, timer = null;
let ticks = [];

function send(kind) {
  const now = performance.now();
  if (kind === 'step') { ticks.push(now); ticks = ticks.filter((t) => now - t < 2000); }
  const span = ticks.length > 1 ? (now - ticks[0]) / 1000 : 0;
  postMessage({ kind, W, H, words, gen, running, pop: lifeCall('live', W, H, words), rate: span ? (ticks.length - 1) / span : 0 });
}
function set(next, reset) {
  if (next === '') { postMessage({ kind: 'error', text: 'That pattern does not fit on this board.' }); return; }
  words = next;
  if (reset) { gen = 0; ticks = []; }
  send('board');
}
function step() { words = lifeCall('advance', W, H, words, 1); gen += 1; send('step'); }
function loop() {
  clearTimeout(timer);
  if (!running) return;
  const t0 = performance.now();
  step();
  timer = setTimeout(loop, Math.max(0, delay - (performance.now() - t0)));
}

const actions = {
  pattern: (m) => set(lifeCall('pattern', W, H, m.name), true),
  random: (m) => set(lifeCall('random', W, H, m.seed), true),
  clear: () => { running = false; set(lifeCall('clear', W, H), true); },
  flip: (m) => set(lifeCall('flip', W, H, words, m.x, m.y), false),
  run: (m) => { running = m.on; ticks = []; send('board'); loop(); },
  step: () => { running = false; clearTimeout(timer); step(); },
  speed: (m) => { delay = m.delay; loop(); },
};
let ready = false;
onmessage = (e) => {
  if (!ready) return;
  try { actions[e.data.kind](e.data); } catch (err) { running = false; postMessage({ kind: 'error', text: String(err.message || err) }); }
};

(async () => {
  const fetchOk = async (url) => { const r = await fetch(url); if (!r.ok) throw new Error(`${url}: HTTP ${r.status}`); return r; };
  const files = [...LIFE_MODULES, 'web'];
  const [wasm, ...texts] = await Promise.all([
    fetchOk('/wasm/ailang.wasm').then((r) => r.arrayBuffer()),
    ...files.map((f) => fetchOk(`ail/${f}.ail`).then((r) => r.text())),
  ]);
  const go = new Go();
  const { instance } = await WebAssembly.instantiate(wasm, go.importObject);
  go.run(instance);
  while (typeof globalThis.ailangCall !== 'function') await new Promise((r) => setTimeout(r, 10));
  lifeLoad((f) => texts[files.indexOf(f)]);
  ready = true;
  postMessage({ kind: 'ready', version: globalThis.ailangVersion().version });
})().catch((err) => postMessage({ kind: 'fatal', text: String(err.message || err) }));
