// Loads the AILANG modules into the WASM host and wraps the calls. Shared by
// worker.js and test.cjs, so the test runs the code the page runs.
const LIFE_MODULES = ['kernel', 'grid', 'packed', 'rle', 'patterns'];

function lifeLoad(read) {
  const load = (name, file) => {
    const r = globalThis.ailangLoadModule(name, read(file));
    if (!r.success) throw new Error(`${file}.ail: ${r.error}`);
  };
  LIFE_MODULES.forEach((m) => load(`sunholo/life/${m}`, m));
  load('life_web', 'web');
}

function lifeCall(fn, ...args) {
  const r = globalThis.ailangCall('life_web', fn, ...args);
  if (!r.success) throw new Error(`${fn}: ${r.error}`);
  return r.result;
}

if (typeof module !== 'undefined') module.exports = { LIFE_MODULES, lifeLoad, lifeCall };
