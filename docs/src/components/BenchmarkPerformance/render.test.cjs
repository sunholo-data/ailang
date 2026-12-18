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
const { languageGap } = require('./Headline.jsx');
const { costChartLayout } = require('./CostChart.jsx');
const { EloHistoryView } = require('../EloHistory/index.jsx');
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

const render = latest => renderToStaticMarkup(React.createElement(PerformanceView, { latest, rows: evidenceRows(latest), source: 'fallback' }));
const pick = (model, harness, passes, runs, cost, ms = null) => ({ model, harness, passes, runs, passRate: passes / runs,
  costPerSuccessUsd: cost, costBasis: harness === 'direct_api' ? 'metered' : 'list-price-equivalent', medianMsToPass: ms, medianTurns: 4 });
const uc = (id, mode, lang, compared, extra = {}) => ({ id, title: `Job ${id}`, realWork: `Work for ${id}.`, mode, lang, version: 'v1.0.0-rc.4',
  compared, strongest: compared[0], value: compared[compared.length - 1], fastest: null, excluded: [], ...extra });

test('the page renders the slim table, groups and one trend chart; ELO is not on it', () => {
  const html = render(fixture());
  assert.match(html, /Gemini 4 Argon/);
  assert.match(html, /49 \/ 49 runs/);
  assert.match(html, /0\/2 Core tasks/);
  assert.match(html, /Measured on v0.saved — compare these/);
  assert.match(html, /Fewer than 20 runs on v0.saved — too few to rank/);
  assert.match(html, /Static fallback copy/);
  assert.match(html, /AILANG and Python over releases/);
  assert.match(html, /How to read these numbers/);
  assert(!html.includes('Model ELO over releases'), 'the ELO history lives on the ELO page');
  assert(!html.includes('<th scope="col">ELO</th>'), 'no ELO column in the table');
  assert(!/>2000</.test(html), 'no rating appears in the table');
  assert(html.indexOf('Gemini 4 Argon') < html.indexOf('too few to rank'), 'the 49-run model sits above the small samples');
  assert(!html.includes('Which model to use'), 'no picks section when the snapshot has none');
  assert(!html.includes('enough runs on the current release'), 'an old snapshot without picks is not told "no model qualifies"');
});

test('scoped cells never borrow all-task cost or fabricate missing Python', () => {
  const latest = fixture(), row = latest.benchmarkEvidence.rows[0];
  row.scopes.all.ailang.costs = { metered: { runs: 49, complete: true, perSuccessUsd: 9.999 } };
  row.scopes.core = { ailang: s(2,2,['c1','c2']) };
  const rows = evidenceRows(latest);
  const html = renderToStaticMarkup(React.createElement(Table, { rows: [rows[0]], scope: 'core', lang: 'ailang', current: 'v0.saved', onSelect() {} }));
  assert(!html.includes('$9.999'));
  assert.match(html, /Python not measured/);
  assert(!html.includes('<strong>0.0%</strong>'), 'absent Python is not a measured zero');
  const detail = renderToStaticMarkup(React.createElement(Detail, { row: rows[0], scope: 'frontier', lang: 'ailang', current: 'v0.saved', onClose() {} }));
  assert.match(detail, /No measurements retained/);
  rows[0].scopes.all.ailang.outputTokens = 0;
  const tokens = renderToStaticMarkup(React.createElement(Detail, { row: rows[0], scope: 'all', lang: 'ailang', current: 'v0.saved', onClose() {} }));
  assert.match(tokens, /Output tokens<strong>Not retained/);
});

test('Python is a tick on the AILANG bar, with its value as text', () => {
  const latest = fixture();
  latest.benchmarkEvidence.rows[0].scopes.all.python = s(40, 30, []);
  const html = render(latest);
  assert.match(html, /left:calc\(75% - 1px\)/, 'the tick sits at the Python rate');
  assert.match(html, /Python 75.0% · 30 \/ 40/, 'the orange mark carries a visible label');
});

test('the detail drawer carries the ELO the table dropped, and says when there is none', () => {
  const rows = evidenceRows(fixture()), by = id => rows.find(r => r.id === id);
  const detail = row => renderToStaticMarkup(React.createElement(Detail, { row, scope: 'all', lang: 'ailang', current: 'v0.saved', onClose() {} }));
  assert.match(detail(by('argon')), /ELO<strong>Passed everything/);
  assert.match(detail(by('rated')), /ELO<strong>—<\/strong><span>Too few runs on the current release to rate/, 'a 2-run rating is not shown');
  const rated = by('rated'); rated.scopes.all.ailang = { ...s(30, 20, ['c1','c2']), versions: { 'v0.saved': 30 } };
  assert.match(detail(rated), /ELO<strong>2000/);
});

test('headline tiles and the jobs table show the published picks', () => {
  const latest = fixture();
  const strong = pick('agy-gemini-4-hydrogen', 'agy', 59, 59, 0.224, 38000), cheap = pick('claude-haiku-5-5', 'claude', 61, 62, 0.013, 14000);
  const a = [pick('gemini-4-hydrogen', 'direct_api', 61, 61, 0.096), pick('gpt6-luna', 'direct_api', 56, 61, 0.005), pick('claude-haiku-5-5', 'direct_api', 56, 61, 0.0016)];
  const p = [pick('gemini-4-hydrogen', 'direct_api', 56, 60, 0.02), pick('gpt6-luna', 'direct_api', 58, 60, 0.0005), pick('claude-haiku-5-5', 'direct_api', 51, 60, 0.0008)];
  latest.recommendations = { rules: 'Current release only.', tiers: [{ tier: 'core', realWork: 'Everyday programs', examples: 'parse CSV' }], useCases: [
    uc('agent-ailang', 'agent', 'ailang', [strong, cheap], { fastest: cheap, excluded: [{ model: 'pi-qwen3-8-27b', harness: 'pi', reason: 'local model: see the local-model leaderboard' }] }),
    uc('single-ailang', 'standard', 'ailang', a, { value: a[2], excluded: [{ model: 'claude-opus-5-5', harness: 'direct_api', reason: 'too few runs on this release' }] }),
    uc('single-python', 'standard', 'python', p, { strongest: p[1], value: p[1] }),
  ] };
  const html = render(latest);
  assert.match(html, /Strongest.*100%.*Gemini 4 hydrogen/s);
  assert.match(html, /AILANG vs Python.*\+7 points/s, 'median of +7, -5, +7');
  assert.match(html, /AILANG ahead for 2,\s*behind for 1/);
  assert.match(html, /Which model to use/);
  assert.match(html, /agy gemini 4 hydrogen via agy/);
  assert.match(html, /Claude Haiku 5.5 via Claude Code/);
  assert.match(html, /14 s median/);
  assert.match(html, /Claude Opus 5.5 \(too few runs on this release\)/);
  assert.match(html, /pi qwen3.8 27b \(local model\)/);
  assert.match(html, /pass rate against cost per solved task/);
  assert(html.indexOf('AILANG vs Python') < html.indexOf('Compare models'), 'the headline sits above the table');
});

test('languageGap pairs the same model and harness on the same release only', () => {
  const a = uc('a', 'standard', 'ailang', [pick('m1', 'direct_api', 9, 10, 1), pick('m2', 'direct_api', 5, 10, 1), pick('m3', 'x', 10, 10, 1)]);
  const p = uc('p', 'standard', 'python', [pick('m1', 'direct_api', 8, 10, 1), pick('m2', 'direct_api', 7, 10, 1), pick('m3', 'y', 1, 10, 1)]);
  const g = languageGap(a, p);
  assert.equal(g.pairs.length, 2, 'm3 ran in different harnesses: not a pair');
  assert.deepEqual([g.median, g.ahead, g.behind], [-5, 1, 1], 'even count: mean of the middle two, rounded');
  assert.equal(languageGap(a, { ...p, version: 'v0.old' }), null, 'different releases are not compared');
});

test('the cost chart drops uncosted models and keeps labels apart', () => {
  // The live rc.4 single-call set: Sonnet and Flash tie at 95% a few pixels apart, so right-hand labels collide.
  const pts = [pick('gemini-4-hydrogen', 'direct_api', 61, 61, 0.096), pick('gpt6-1-terra', 'direct_api', 59, 61, 0.0415), pick('claude-sonnet-5-5', 'direct_api', 58, 61, 0.0119),
    pick('gemini-3-8-flash', 'direct_api', 58, 61, 0.0556), pick('claude-haiku-5-5', 'direct_api', 56, 61, 0.0016), pick('gpt6-luna', 'direct_api', 56, 61, 0.005),
    pick('or-deepseek-v4-1-flash', 'direct_api', 53, 61, 0.0018), pick('or-glm-5-3-flash', 'direct_api', 48, 61, 0.0103), pick('gemini-3-5-flash-lite', 'direct_api', 36, 61, 0.0289),
    pick('no-cost', 'direct_api', 50, 61, null)];
  const l = costChartLayout(pts, pts[0], pts[2]); // live picks: Hydrogen strongest, Sonnet best value
  assert.equal(l.placed.length, 9, 'a model with no cost is not plotted at zero');
  const boxes = l.placed.map(d => d.label), dots = l.placed.map(d => ({ x: d.cx - 6, y: d.cy - 6, w: 12, h: 12 }));
  const hit = (x, y) => x.x < y.x + y.w && y.x < x.x + x.w && x.y < y.y + y.h && y.y < x.y + x.h;
  boxes.forEach((b, i) => dots.forEach((d, j) => assert(!hit(b, d), `${l.placed[i].text} label covers the ${l.placed[j].text} dot`)));
  for (let i = 0; i < boxes.length; i++) for (let j = i + 1; j < boxes.length; j++) {
    const [x, y] = [boxes[i], boxes[j]];
    // Boxes carry 6px of padding, so a sliver of overlap is still clear text.
    const area = Math.max(0, Math.min(x.x + x.w, y.x + y.w) - Math.max(x.x, y.x)) * Math.max(0, Math.min(x.y + x.h, y.y + y.h) - Math.max(x.y, y.y));
    assert(area < 20, `${l.placed[i].text} and ${l.placed[j].text} overlap (${Math.round(area)} px²)`);
  }
  const dist = (b, x, y) => Math.hypot(Math.max(b.x - x, 0, x - b.x - b.w), Math.max(b.y - y, 0, y - b.y - b.h));
  l.placed.forEach((d, i) => l.placed.forEach(o => assert(o === d || d.label.beside || dist(d.label, o.cx, o.cy) >= dist(d.label, d.cx, d.cy),
    `${d.text} label sits nearer the ${o.text} dot than its own`)));
  assert.deepEqual(l.xTicks.map(t => t.v), [0.001, 0.01, 0.1]);
  assert.equal(costChartLayout([pts[0]], pts[0], pts[0]), null, 'one dot is not a chart');
});

test('the ELO page renders the rating history moved from the leaderboard', () => {
  const html = renderToStaticMarkup(React.createElement(EloHistoryView, { latest: fixture() }));
  assert.match(html, /Model ELO over releases/);
  assert.match(html, /Fixed-panel language-direction evidence/);
});

test('a frontier-only flagship leaves the ranked table and appears in the frontier panel', () => {
  const latest = fixture();
  latest.benchmarkEvidence.rows.push({ id: 'neon', model: 'gemini-4-neon', mode: 'standard', harness: 'direct_api', scopes: { all: { ailang: s(3,2,[]) } } });
  latest.frontierPanels = [{ mode: 'standard', version: 'v0.saved', tiers: ['frontier'], benchmarks: ['f_merge', 'f_ssa'], models: [
    { model: 'gemini-4-neon', harness: 'direct_api', frontierOnly: true, lower: { runs: 0, passes: 0 },
      cells: { f_merge: { ailang: { runs: 1, passes: 0 }, python: { runs: 1, passes: 0 } }, f_ssa: { ailang: { runs: 1, passes: 1 } } } },
    { model: 'gemini-4-argon', harness: 'direct_api', frontierOnly: false, lower: { runs: 47, passes: 47 },
      cells: { f_merge: { ailang: { runs: 1, passes: 1 } }, f_ssa: { ailang: { runs: 1, passes: 1 } } } },
  ] }];
  const html = render(latest);
  const table = html.slice(html.indexOf('id="compare-models"'), html.indexOf('id="frontier-tasks"'));
  assert(!table.includes('Gemini 4 neon'), 'the flagship is not in the ranked table');
  assert.match(table, /Gemini 4 Argon/, 'a fully measured model stays in the table');
  const panel = html.slice(html.indexOf('id="frontier-tasks"'));
  assert.match(panel, /Gemini 4 neon.*Flagship · frontier tasks only/s);
  assert.match(panel, /Not run · assumed to pass/);
  assert.match(panel, /47\/47.*measured/s, 'a fully measured model shows its measured lower tiers');
  assert.match(panel, /✗<span class="style_srOnly"> failed/);
  assert.match(panel, /one task is 50 points/);
  assert.match(panel, /1\/2.*Python 0\/1/s, 'frontier totals count only tasks that ran');
  assert.match(html, /Not ranked: Gemini 4 neon, which ran the frontier tasks only/);
  assert(!html.includes('Not ranked: Gemini 4 Argon'));
});

test('no frontier panel and no "not ranked" note when the snapshot has none', () => {
  const html = render(fixture());
  assert(!html.includes('id="frontier-tasks"'));
  assert(!html.includes('Not ranked:'));
});

test('the detail drawer shows cohort efficiency scores when present on the snapshot', () => {
  const latest = fixture();
  latest.models = { 'gemini-4-argon': { efficiencyStandard: { rel_token_score: 0.931 } } };
  latest.benchmarkEvidence.rows.push({ id: 'haiku-agt', model: 'claude-haiku-5-5', mode: 'agent', harness: 'claude', scopes: { all: { ailang: s(62, 61, ['c1', 'c2']) } } });
  latest.agentModels = { 'claude-haiku-5-5': { efficiencyAgent: { rel_speed_score: 0.974, rel_turn_score: 0.955, pairwise_speed_win_rate: 0.961, pairwise_turn_win_rate: 0.807 } } };
  const rows = evidenceRows(latest);
  const stdHtml = renderToStaticMarkup(React.createElement(Detail, { row: rows.find(r => r.id === 'argon'), scope: 'all', lang: 'ailang', current: 'v0.saved', onClose() {} }));
  assert.match(stdHtml, /Token efficiency<strong>93\.1%/);
  assert(!stdHtml.includes('Speed score'), 'unmeasured standard speed is omitted');
  const agtHtml = renderToStaticMarkup(React.createElement(Detail, { row: rows.find(r => r.id === 'haiku-agt'), scope: 'all', lang: 'ailang', current: 'v0.saved', onClose() {} }));
  assert.match(agtHtml, /Speed score<strong>97\.4%<\/strong><span>Pairwise speed wins: 96\.1%/);
  assert.match(agtHtml, /Turn efficiency<strong>95\.5%<\/strong><span>Pairwise turn wins: 80\.7%/);
});
