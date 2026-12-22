// node docs/static/demos/life/test.cjs [ailang.wasm] [wasm_exec.js]
// Loads the shipped modules into the real WASM host and checks known patterns.
const fs = require('fs');
const path = require('path');
const root = path.resolve(__dirname, '../../../..');
const wasm = process.argv[2] || path.join(root, 'bin/ailang.wasm');
require(path.resolve(process.argv[3] || path.join(root, 'docs/static/wasm/wasm_exec.js')));
const { lifeLoad, lifeCall } = require('./life_core.js');
const assert = require('assert');

(async () => {
  const go = new Go();
  const { instance } = await WebAssembly.instantiate(fs.readFileSync(wasm), go.importObject);
  go.run(instance);
  while (typeof globalThis.ailangCall !== 'function') await new Promise((r) => setTimeout(r, 10));
  lifeLoad((f) => fs.readFileSync(path.join(__dirname, 'ail', `${f}.ail`), 'utf8'));
  const [W, H] = [96, 64];
  const names = [...fs.readFileSync(path.join(__dirname, 'index.html'), 'utf8').matchAll(/<option value="(\w+)"/g)].map((m) => m[1]);
  assert.strictEqual(names.length, 8);
  for (const n of names) assert.notStrictEqual(lifeCall('pattern', W, H, n), '', n);
  assert.strictEqual(lifeCall('pattern', W, H, 'nonsense'), '');
  const gun = lifeCall('pattern', W, H, 'gosperGun');
  assert.strictEqual(lifeCall('live', W, H, gun), 36);
  assert.strictEqual(lifeCall('live', W, H, lifeCall('advance', W, H, gun, 30)), 41);
  const glider = lifeCall('pattern', W, H, 'glider');
  assert.strictEqual(lifeCall('advance', W, H, glider, 4 * 192), glider, 'glider returns after wrapping');
  const one = lifeCall('flip', W, H, lifeCall('clear', W, H), 95, 63);
  assert.strictEqual(lifeCall('live', W, H, one), 1);
  assert.strictEqual(lifeCall('flip', W, H, one, 95, 63), lifeCall('clear', W, H));
  let s = lifeCall('random', W, H, 1);
  const t = performance.now(); let k = 0;
  while (performance.now() - t < 2000) { s = lifeCall('advance', W, H, s, 1); lifeCall('live', W, H, s); k++; }
  console.log(`life demo OK, ${(k / 2).toFixed(0)} generations/s at ${W}x${H}`);
  process.exit(0);
})().catch((e) => { console.error(e); process.exit(1); });
