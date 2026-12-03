// Render actual React components against a small saved-evidence fixture.
// No provider, browser service, live JSON or model call is involved.
const fs = require('node:fs');
const test = require('node:test');
const assert = require('node:assert/strict');
const babel = require('@babel/core');
const React = require('react');
const { renderToStaticMarkup } = require('react-dom/server');

require.extensions['.jsx'] = (module, filename) => {
  const output = babel.transformSync(fs.readFileSync(filename, 'utf8'), {
    filename, babelrc: false, configFile: false,
    presets: [[require.resolve('@babel/preset-react'), { runtime: 'automatic' }]],
    // Match the docs bundle's loose spread transform: iterable Set values
    // must be converted explicitly rather than treated as arrays.
    plugins: [[require.resolve('@babel/plugin-transform-spread'), { loose: true }],
      require.resolve('@babel/plugin-transform-modules-commonjs')],
  });
  module._compile(output.code, filename);
};
require.extensions['.css'] = module => { module.exports = { __esModule: true,
  default: new Proxy({}, { get: (_, name) => `style_${String(name)}` }) }; };
const { PerformanceView } = require('./index.jsx');
const Table = require('./ComparisonTable.jsx').default;
const Detail = require('./EvidenceDetail.jsx').default;
const { evidenceRows } = require('../../lib/benchmarkEvidence.mjs');
const s = (runs, passes, coreCompleted) => ({ runs, passes, coreCompleted, benchmarks: coreCompleted,
  firstAttemptPasses: passes, firstAttemptUnknown: 0, repairs: 0, versions: { 'v0.saved': runs },
  lastRun: '2026-10-13T12:00:00Z', latestVersion: 'v0.saved', costs: {}, timing: {}, outcomes: {} });
const fixture = () => ({ version: 'v0.publication', timestamp: '2026-10-23T12:00:00Z', history: [
  { version: 'v0.saved', timestamp: '2026-10-13', totalRuns: 49, languageStats: { ailang: { total_runs: 49, success_rate: 1 } }, ratings: { models: { rated: 2000 }, anchor_version: 'a' } },
], benchmarkEvidence: { schemaVersion: 1, requiredCoreIds: ['c1','c2'], rows: [
  { id: 'argon', model: 'gemini-4-argon', mode: 'standard', harness: 'direct_api', scopes: { all: { ailang: s(49,49,['c1','c2']) } } },
  { id: 'astra', model: 'gpt6-astra', mode: 'standard', harness: 'direct_api', scopes: { all: { ailang: s(3,3,[]) } } },
  { id: 'rated', model: 'rated', mode: 'standard', harness: 'direct_api', scopes: { all: { ailang: s(2,1,['c1','c2']) } } },
] }, ratings: { standard: { byLang: { ailang: { models: [{ id: 'rated', elo: 2000 }] } } } } });

test('production React view renders Argon, provisional Astra and overall plots', () => {
  const latest = fixture();
  const html = renderToStaticMarkup(React.createElement(PerformanceView, { latest, rows: evidenceRows(latest), source: 'fallback' }));
  assert.match(html, /Gemini 4 Argon/);
  assert.match(html, /49 \/ 49 runs/);
  assert.match(html, /0\/2 Core tasks/);
  assert.match(html, /Measured on v0.saved — compare these/);
  assert.match(html, /Passed everything/, 'an unbeaten model reads as unrated, not as top of a ranking');
  assert.match(html, /Fewer than 20 runs on v0.saved — too few to rank/);
  assert.match(html, /Too few runs to rate/, 'a rating from a 2-run sample is not shown as comparable');
  assert.match(html, /Static fallback copy/);
  assert.match(html, /Model ELO over releases/);
  assert.match(html, /AILANG and Python pass rates/);
  assert.match(html, /Version not retained|v0.saved/);
  assert(!html.includes('stale (fallback'), 'static fallback is not automatically stale');
  assert(html.indexOf('Gemini 4 Argon') < html.indexOf('too few to rank'), 'the 49-run model sits above the small samples');
});

test('React scoped cells never borrow all-task cost or fabricate missing Python', () => {
  const latest = fixture(), row = latest.benchmarkEvidence.rows[0];
  row.scopes.all.ailang.costs = { metered: { runs: 49, complete: true, perSuccessUsd: 9.999 } };
  row.scopes.core = { ailang: s(2,2,['c1','c2']) };
  const rows = evidenceRows(latest);
  const html = renderToStaticMarkup(React.createElement(Table, { rows: [rows[0]], scope: 'core', lang: 'ailang', sort: 'elo', showPython: true, onSelect() {} }));
  assert(!html.includes('$9.999'));
  assert.match(html, /Not measured/);
  assert(!html.includes('<strong>0.0%</strong>'), 'absent Python is not a measured zero');
  const detail = renderToStaticMarkup(React.createElement(Detail, { row: rows[0], scope: 'frontier', lang: 'ailang', onClose() {} }));
  assert.match(detail, /No measurements retained/);
  rows[0].scopes.all.ailang.outputTokens = 0;
  const tokens = renderToStaticMarkup(React.createElement(Detail, { row: rows[0], scope: 'all', lang: 'ailang', onClose() {} }));
  assert.match(tokens, /Output tokens<strong>Not retained/);
});

test('Which-model section renders the published picks, and is absent without them', () => {
  const pick = (model, harness, passes, runs, cost, ms) => ({ model, harness, passes, runs, passRate: passes / runs,
    costPerSuccessUsd: cost, costBasis: 'list-price-equivalent', medianMsToPass: ms, medianTurns: 4 });
  const strong = pick('agy-gemini-4-hydrogen', 'agy', 59, 59, 0.224, 38000), cheap = pick('claude-haiku-5-5', 'claude', 61, 62, 0.013, 14000);
  const latest = fixture();
  latest.recommendations = { rules: 'Current release only.', tiers: [{ tier: 'core', realWork: 'Everyday programs', examples: 'parse CSV' }],
    useCases: [{ id: 'agent-ailang', title: 'Coding agent writing AILANG', realWork: 'An agent with a shell.', mode: 'agent', lang: 'ailang',
      version: 'v1.0.0-rc.4', strongest: strong, value: cheap, fastest: cheap, compared: [strong, cheap],
      excluded: [{ model: 'pi-qwen3-8-27b', harness: 'pi', reason: 'local model' }] }] };
  const html = renderToStaticMarkup(React.createElement(PerformanceView, { latest, rows: evidenceRows(latest), source: 'fallback' }));
  assert.match(html, /Which model to use/);
  assert.match(html, /agy-gemini-4-hydrogen via agy/);
  assert.match(html, /claude-haiku-5-5 via Claude Code/);
  assert.match(html, /61\/62 passed \(98%\) · \$0.013 per solved task · 14 s median · 4 turns/);
  assert.match(html, /Fastest: claude-haiku-5-5/, 'the fastest pick that is also the value pick is not repeated as a card');
  assert.match(html, /What the task tiers mean in real AILANG work/);
  assert.match(html, /pi-qwen3-8-27b \(local model\)/);
  assert(html.indexOf('Which model to use') < html.indexOf('Model ELO over releases'), 'the advice sits above the trends');
  const bare = renderToStaticMarkup(React.createElement(PerformanceView, { latest: fixture(), rows: evidenceRows(fixture()), source: 'fallback' }));
  assert(!bare.includes('Which model to use</h2>'), 'no section when the snapshot has no recommendations');
});
