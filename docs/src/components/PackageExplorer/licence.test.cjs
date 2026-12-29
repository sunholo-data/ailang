// A package page states a licence only if the author declared one.
const fs = require('node:fs');
const Module = require('node:module');
const path = require('node:path');
const test = require('node:test');
const assert = require('node:assert/strict');
const babel = require('@babel/core');
const React = require('react');
const { renderToStaticMarkup } = require('react-dom/server');

require.extensions['.jsx'] = (module, filename) => {
  const output = babel.transformSync(fs.readFileSync(filename, 'utf8'), {
    filename, babelrc: false, configFile: false,
    presets: [[require.resolve('@babel/preset-react'), { runtime: 'automatic' }]],
    plugins: [require.resolve('@babel/plugin-transform-modules-commonjs')],
  });
  module._compile(output.code, filename);
};
require.extensions['.css'] = module => { module.exports = { __esModule: true, default: {} }; };

// The live registry data, set per test in place of the hook that fetches it.
let index;
const load = Module._load;
Module._load = (request, ...rest) => request === '@site/src/hooks/useRegistryData'
  ? { usePackageDetail: () => ({ data: { index, versions: [], dependents: [] }, stale: false }) }
  : load(request, ...rest);
const PackageDetail = require(path.join(__dirname, 'PackageDetail.jsx')).default;

const page = entry => {
  index = { name: 'test/x', latest: '0.1.0', ...entry };
  return renderToStaticMarkup(React.createElement(PackageDetail, { packageName: 'test/x', staticData: index }));
};

test('a declared licence is shown as the author\'s statement', () => {
  assert.match(page({ license: 'MIT' }), /Declared by the author: licence MIT/);
});

test('a missing licence is not filled in', () => {
  assert.doesNotMatch(page({}), /licen[cs]e|apache|\bMIT\b/i);
});
