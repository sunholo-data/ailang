// Render the speed components against a small fixture and the real data file.
const fs = require('node:fs');
const test = require('node:test');
const assert = require('node:assert/strict');
const Module = require('node:module');
const babel = require('@babel/core');
const React = require('react');
const { renderToStaticMarkup } = require('react-dom/server');

const compile = (module, filename) => module._compile(babel.transformSync(fs.readFileSync(filename, 'utf8'), {
  filename, babelrc: false, configFile: false,
  presets: [[require.resolve('@babel/preset-react'), { runtime: 'automatic' }]],
  plugins: [require.resolve('@babel/plugin-transform-modules-commonjs')],
}).code, filename);
require.extensions['.jsx'] = compile;
require.extensions['.css'] = (module) => { module.exports = {}; };
const plain = require.extensions['.js'];
require.extensions['.js'] = (module, filename) => (filename.includes('/src/constants/') ? compile : plain)(module, filename);
const load = Module._load;
Module._load = (name, ...rest) => (name === '@docusaurus/Link'
  ? { __esModule: true, default: ({ to, children }) => React.createElement('a', { href: to }, children) }
  : load(name, ...rest));

const { SpeedView } = require('./index.jsx');
const SpeedPrograms = require('./SpeedPrograms.jsx').default;
const real = require('../../data/speed.json');

const text = (el) => renderToStaticMarkup(el).replace(/<style[\s\S]*?<\/style>/g, '').replace(/<[^>]+>/g, ' ').replace(/\s+/g, ' ');
const figures = {
  measured: '2030-01-02', release: 'v2.0.0', cpu: 'Test CPU', python: '9.9',
  releases: [{ version: 'v1.0.0', date: '2029-01-01', note: '' }, { version: 'v2.0.0', date: '2030-01-01', note: '' }],
  small: [{ id: 'loop', name: 'Loop', what: 'a loop', ms: { 'v1.0.0': 1000, 'v2.0.0': 20, python: 40 } }],
  large: [{ name: 'a/quick', ailang: 100, vm: 400, python: 400 }, { name: 'slow', ailang: 400, vm: 400, python: 100 }],
};

test('the home page names the release, the gain and the losses', () => {
  const t = text(React.createElement(SpeedView, { figures, stable: 'v2.0.0' }));
  assert.match(t, /AILANG v2\.0\.0 20 ms/);
  assert.match(t, /Python 9\.9 40 ms/);
  assert.match(t, /50× as fast as AILANG v1\.0\.0/);
  assert.match(t, /Of 2 larger ones, 1 are still slower than Python/);
  assert.doesNotMatch(t, /not measured yet/);
});

test('both components say so when a newer release is not measured', () => {
  for (const C of [SpeedView, SpeedPrograms]) {
    assert.match(text(React.createElement(C, { figures, stable: 'v2.1.0' })), /latest release is v2\.1\.0, which is not measured yet/);
  }
});

test('4 times as fast and 4 times as slow draw equally long bars', () => {
  const widths = [...renderToStaticMarkup(React.createElement(SpeedPrograms, { figures, stable: 'v2.0.0' }))
    .matchAll(/speed-bar (is-\w+)" style="width:([\d.]+)%/g)].map((m) => [m[1], m[2]]);
  assert.deepEqual(widths, [['is-ailang', '78'], ['is-python', '78']]);
  // Equal percentages mean equal lengths only while both halves are equally wide.
  const css = fs.readFileSync(`${__dirname}/speed.css`, 'utf8');
  for (const [, columns] of css.matchAll(/\.speed-program \{[^}]*grid-template-columns: ([^;]+);/g)) {
    assert.match(columns, / 1fr 1fr$/);
  }
});

test('the saved data renders without gaps', () => {
  for (const C of [SpeedView, SpeedPrograms]) {
    assert.doesNotMatch(renderToStaticMarkup(React.createElement(C, { figures: real })), /NaN|undefined|Infinity/);
  }
});
