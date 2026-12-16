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
const { ThirdPartyView, modelRows } = require('./index.jsx');
const TesseraCharts = require('./TesseraCharts.jsx').default;
const { TESSERA_PILOT } = require('./TesseraCharts.jsx');
const PleCharts = require('./PleCharts.jsx').default;
const {
  PLE_PILOT,
  PLE_DEEPSEEK,
  PleHero,
  PleSameModelComparison,
  PleLeaderboardContext,
  PleRealWorldAnatomy,
  PleArchitectureDiagram,
  PleWhyDiagram,
  PleProjectPackages,
  PleCostProjector,
  PleContactCta,
  PleLanguageAblationDetails,
} = require('./PleCharts.jsx');

const cell = (source, model, lang, runs, passes, firstTry, extra = {}) => ({ source, model, name: model.toUpperCase(),
  family: 'Fam', lang, runs, passes, firstTry, trials: 3, costUsd: 0, byTier: {}, harnessErrors: 0, ...extra });
const data = () => ({ generated: '2026-12-03', ailangVersions: ['v1.0.0-rc.4'], mode: 'standard', results: [
  cell('pylang', 'm1', 'ailang', 20, 18, 14), cell('pylang', 'm1', 'python', 20, 19, 19),
  cell('esolang', 'm1', 'ailang', 8, 8, 8, { byTier: { easy: { runs: 4, passes: 4, firstTry: 4 }, hard: { runs: 4, passes: 3, firstTry: 3 } } }),
], sources: [
  { id: 'esolang', name: 'EsoLang-Bench', what: 'w', published: 'p', paper: 'https://a', repo: 'https://r', commit: 'f09f50d0ad', licence: 'MIT' },
  { id: 'pylang', name: 'PyLang', what: 'w', published: 'p', paper: 'https://a', repo: 'https://r', commit: '84d9bad207', licence: 'CC' },
] });

test('third-party view shows both languages, the gap with its first-try split, and unrun cells honestly', () => {
  const html = renderToStaticMarkup(React.createElement(ThirdPartyView, { data: data() }));
  assert.match(html, /90%<\/strong> <small>18\/20/);
  assert.match(html, /first try 70%/);
  assert.match(html, /<strong>-5<\/strong> <small>first try -25/, 'AILANG − Python points, overall and first try');
  assert.match(html, /Not run yet/, 'EsoLang Python has no rows: shown as not run, never as 0%');
  assert.match(html, /75% \(3\/4\)/, 'difficulty tier table');
  assert.match(html, /commit <code>84d9bad/);
});

test('modelRows pairs the two languages per model and keeps sources apart', () => {
  const rows = modelRows(data().results, 'pylang');
  assert.equal(rows.length, 1);
  assert.equal(rows[0].ailang.passes, 18);
  assert.equal(rows[0].python.passes, 19);
});

test('published table and the first-try gap headline sit beside ours; paper models are marked', () => {
  const d = data();
  d.sources[1].publishedTable = { caption: 'Table 2', newLanguage: 'PyLang', rows: [
    { model: 'Claude Sonnet 4.5', python: 88.8, firstTry: 55.4, note: 'retired' },
    { model: 'Claude Sonnet 4', python: 86.5, firstTry: 41.8 } ] };
  d.results[0].paperModel = 'M1 in the paper';
  const html = renderToStaticMarkup(React.createElement(ThirdPartyView, { data: d }));
  assert.match(html, /PyLang -45 to -33 points<\/strong> for the authors/, 'their first-try gaps, rounded');
  assert.match(html, /AILANG -25 points<\/strong> for ours \(1 model\)/, 'our first-try gap: 70% - 95%');
  assert.match(html, /Published by the authors/);
  assert.match(html, /Also in the paper, as M1 in the paper/);
  assert.match(html, /<td>55.4%<\/td>/);
});

test('a noted cell is shown with its note and left out of the headline range, which names it', () => {
  const d = data();
  d.sources[1].publishedTable = { caption: 'T', newLanguage: 'PyLang', rows: [{ model: 'X', python: 90, firstTry: 50 }] };
  const py = d.results.find(r => r.source === 'pylang' && r.lang === 'python');
  py.note = 'Prose before code.';
  const html = renderToStaticMarkup(React.createElement(ThirdPartyView, { data: d }));
  assert.match(html, /\* Prose before code\./);
  assert.doesNotMatch(html, /AILANG -25 points/, 'the noted model is not in the range');
  assert.doesNotMatch(html, /Gap to Python on the first try: <strong>PyLang/, 'no clean model left: no headline');
});

test('TesseraCharts renders headline tiles, mean bar chart, and exact 18/18 tape pass matrix', () => {
  const html = renderToStaticMarkup(React.createElement(TesseraCharts));
  assert.match(html, /8\/8/);
  assert.match(html, /\+1\.34 \/ 8/);
  assert.match(html, /0 \/ 48/);
  assert.match(html, /Scidonia raw 5\.67/);
  assert.match(html, /Lean 6\.17/);
  assert.match(html, /1\/3\*/);
  assert.match(html, /0\/3\*/);
  // Sanity-check every arm's per-tape sum matches its reported mean (within rounding).
  for (const m of TESSERA_PILOT.models) {
    for (const arm of m.arms) {
      const total = Object.values(arm.tapes).reduce((a, b) => a + b, 0);
      assert.equal(Number((total / 3).toFixed(2)), arm.mean, `${m.id} ${arm.id} tape sum`);
    }
  }
});

test('PleCharts and showcase components render hero hook, leaderboard context, architecture diagrams, input-output cards, and zero internal billing notes', () => {
  const heroHtml = renderToStaticMarkup(React.createElement(PleHero));
  const sameModelHtml = renderToStaticMarkup(React.createElement(PleSameModelComparison));
  const fullHtml = renderToStaticMarkup(React.createElement(PleCharts));
  const compactHtml = renderToStaticMarkup(React.createElement(PleCharts, { compact: true }));
  const lbHtml = renderToStaticMarkup(React.createElement(PleLeaderboardContext));
  const anatomyHtml = renderToStaticMarkup(React.createElement(PleRealWorldAnatomy));
  const archHtml = renderToStaticMarkup(React.createElement(PleArchitectureDiagram));
  const whyHtml = renderToStaticMarkup(React.createElement(PleWhyDiagram));
  const packagesHtml = renderToStaticMarkup(React.createElement(PleProjectPackages));
  const costHtml = renderToStaticMarkup(React.createElement(PleCostProjector));
  const ctaHtml = renderToStaticMarkup(React.createElement(PleContactCta));
  const ablationHtml = renderToStaticMarkup(React.createElement(PleLanguageAblationDetails));

  const combined = [heroHtml, sameModelHtml, fullHtml, compactHtml, lbHtml, anatomyHtml, archHtml, whyHtml, packagesHtml, costHtml, ctaHtml, ablationHtml].join('\n');
  assert.doesNotMatch(combined, /\$0 billed/i);
  assert.doesNotMatch(combined, /flat-rate/i);
  assert.doesNotMatch(combined, /no Z3/i);
  assert.doesNotMatch(combined, /without Z3/i);

  // Main-flow components must present ONE cohesive DeepSeek-V4.1-Flash headline with zero GLM/two-result clutter
  const mainFlow = [heroHtml, sameModelHtml, compactHtml, anatomyHtml, archHtml, whyHtml, packagesHtml, ctaHtml].join('\n');
  assert.doesNotMatch(mainFlow, /GLM 5\.3/i, 'GLM 5.3 ablation stays out of the main page flow');
  assert.doesNotMatch(mainFlow, /0\.214/, 'GLM 0.214 score stays out of the main page flow');
  assert.doesNotMatch(mainFlow, /\+39\.0%/, '+39.0% ablation stays out of the main page flow');

  // Collapsed <details> appendix holds the controlled GLM 5.3 Flash AILANG-vs-Python ablation, closed by default
  assert.match(ablationHtml, /id="language-ablation"/);
  assert.match(ablationHtml, /<details class="style_ablationDetails">/);
  assert.doesNotMatch(ablationHtml, /<details[^>]*\bopen\b/, 'ablation <details> is collapsed by default');
  assert.match(ablationHtml, /GLM 5\.3 Flash/);
  assert.match(ablationHtml, /\+39\.0%/);
  assert.match(ablationHtml, /0\.2137/);

  assert.match(anatomyHtml, /ple-cooling-towers\.webp/);
  assert.match(anatomyHtml, /26,280 hourly weather &amp; load states/);
  assert.match(anatomyHtml, /3 cooling-tower plants/);
  assert.match(anatomyHtml, /Seismic roof diaphragm/);
  assert.match(anatomyHtml, /Phased frame extension/);
  assert.match(anatomyHtml, /aria-selected="true"/);
  assert.match(anatomyHtml, />Selected</);
  assert.match(anatomyHtml, />View →</);
  assert.match(packagesHtml, /ple-seismic-diaphragm\.webp/);
  assert.match(packagesHtml, /ple-crane-extension\.webp/);

  const cssText = fs.readFileSync(require('node:path').join(__dirname, 'ple.module.css'), 'utf8');
  assert.match(cssText, /\.filterBtn\.filterBtnActive/, 'compound selector prevents cssnano rule-merge specificity drop');
  assert.match(cssText, /\.anatomyTab\.anatomyTabActive/);
  assert.match(cssText, /\.plotMiniCard\.plotMiniCardActive/);

  for (const img of ['ple-seismic-diaphragm\\.webp', 'ple-crane-extension\\.webp', 'ple-cooling-towers\\.webp']) {
    const re = new RegExp(img);
    assert.match(sameModelHtml, re, `PleSameModelComparison embeds ${img}`);
    assert.match(fullHtml, re, `PleCharts SVG plot embeds ${img}`);
    assert.match(compactHtml, re, `PleCharts compact SVG plot embeds ${img}`);
    assert.match(lbHtml, re, `PleLeaderboardContext embeds ${img}`);
    assert.match(costHtml, re, `PleCostProjector embeds ${img}`);
  }

  assert.match(heroHtml, /2\.49× the score, 4\.4× cheaper, and 2\.2× quicker — like-for-like on the same model/);
  assert.match(heroHtml, /2\.49× higher score/);
  assert.match(heroHtml, /4\.4× cheaper \(\$0\.68\)/);
  assert.match(heroHtml, /2\.2× quicker \(101 min\)/);
  assert.match(heroHtml, /\+75\.3% vs native dsh/);
  assert.match(heroHtml, /114 proved contracts/);
  assert.match(heroHtml, /ailang-study\.webp/);
  assert.match(heroHtml, /style_heroBackdrop/);
  assert.match(compactHtml, /2\.49× higher score/);
  assert.match(compactHtml, /4\.4× cheaper \(\$0\.68\)/);
  assert.match(compactHtml, /2\.2× quicker \(101 min\)/);
  assert.match(compactHtml, /Read the PLE-Bench study/);
  assert.match(sameModelHtml, /Like-for-like on DeepSeek-V4\.1-Flash: higher score, 4\.4× cheaper, and 2\.2× quicker/);
  assert.match(sameModelHtml, /AILANG \+ Parse \+ World \(ours\)/);
  assert.match(sameModelHtml, /dsh \(DeepSeek native harness\)/);
  assert.match(sameModelHtml, /opencode \(#1 published CLI\)/);
  assert.match(sameModelHtml, /\+75\.3%/);
  assert.match(sameModelHtml, /\+20\.8%/);
  assert.match(lbHtml, /GLM 5\.2 full flagship/);
  assert.match(lbHtml, /0\.033–0\.054/);
  assert.match(fullHtml, /seismic-diaphragm-shear/);
  assert.match(fullHtml, /frame-extension-method/);
  assert.match(fullHtml, /heat-rejection-life-cycle-cost/);

  assert.match(archHtml, /How AILANG Parse, the AILANG harness, and AILANG World work together/);
  assert.match(archHtml, /1 · Document &amp; CAD ingestion/);
  assert.match(archHtml, /2 · Verified agent core/);
  assert.match(archHtml, /Harness written in AILANG/);
  assert.match(archHtml, /ailang-verify/);
  assert.match(archHtml, /114 proved contracts/);
  assert.match(whyHtml, /Standard CLI harnesses/);
  assert.match(whyHtml, /4\.4× cheaper/);
  assert.match(whyHtml, /2\.2× quicker/);
  assert.match(packagesHtml, /Inputs provided/);
  assert.match(packagesHtml, /Deliverables produced \(submission\.zip\)/);
  assert.match(packagesHtml, /3× \.xlsx plant LCC workbooks/);
  assert.match(packagesHtml, /35 contracts/);
  assert.match(costHtml, /\$12\.92/);
  assert.match(ctaHtml, /Get in touch with Sunholo/);

  let z3Sum = 0;
  let worldSum = 0;
  let ailangTurnSum = 0;
  let pyTurnSum = 0;
  let pyRewardSum = 0;
  let ailangRewardSum = 0;
  for (const d of PLE_PILOT.disciplines) {
    assert.equal(d.arms.length, 2, `${d.id} shows clean 2-bar Python vs AILANG comparison`);
    const py = d.arms.find(a => a.id === 'python');
    const ail = d.arms.find(a => a.id === 'ailang');
    assert.ok(py && ail && ail.reward > py.reward, `${d.id} AILANG beats Python`);
    z3Sum += ail.z3Contracts;
    worldSum += ail.worldCalls;
    ailangTurnSum += ail.steps;
    pyTurnSum += py.steps;
    pyRewardSum += py.reward;
    ailangRewardSum += ail.reward;
  }
  assert.equal(z3Sum, PLE_PILOT.summary.totalZ3Contracts);
  assert.equal(z3Sum, 48);
  assert.equal(worldSum, PLE_PILOT.summary.totalWorldActions);
  assert.equal(Math.round(ailangTurnSum / 3), PLE_PILOT.summary.avgTurnsAilang);
  assert.equal(Math.round(pyTurnSum / 3), PLE_PILOT.summary.avgTurnsPython);
  assert.equal(((ailangRewardSum / pyRewardSum - 1) * 100).toFixed(1), '39.0');

  // Verify DeepSeek-V4.1-Flash same-model 3-discipline arithmetic & rankings
  const dsZ3Sum = PLE_DEEPSEEK.runs.reduce((acc, r) => acc + r.z3Contracts, 0);
  assert.equal(dsZ3Sum, 114);
  assert.equal(dsZ3Sum, PLE_DEEPSEEK.summary.totalZ3Contracts);
  const dsMean = PLE_DEEPSEEK.runs.reduce((acc, r) => acc + r.reward, 0) / 3;
  assert.equal(dsMean.toFixed(4), PLE_DEEPSEEK.summary.ailangMean3.toFixed(4));
  const oursDs = PLE_DEEPSEEK.harnesses.find(h => h.id === 'ailang-world');
  const dshDs = PLE_DEEPSEEK.harnesses.find(h => h.id === 'dsh');
  const cliDs = PLE_DEEPSEEK.harnesses.filter(h => h.kind === 'cli');
  assert.equal(cliDs.length, 7);
  for (const h of PLE_DEEPSEEK.harnesses) {
    const calcMean = (h.structural + h.civil + h.mechanical) / 3;
    assert.equal(calcMean.toFixed(4), h.mean3.toFixed(4), `${h.id} 3-discipline mean matches`);
    if (h.id !== 'ailang-world') {
      assert.ok(oursDs.mean3 > h.mean3, `AILANG beats ${h.id} on 3-discipline mean`);
      assert.ok(oursDs.structural > h.structural, `AILANG beats ${h.id} on Structural`);
      assert.ok(oursDs.mechanical > h.mechanical, `AILANG beats ${h.id} on Mechanical`);
    }
  }
  const cli7Mean = cliDs.reduce((acc, h) => acc + h.mean3, 0) / 7;
  assert.equal((oursDs.mean3 / cli7Mean).toFixed(2), '2.49');
  assert.equal(((oursDs.mean3 / dshDs.mean3 - 1) * 100).toFixed(1), '75.3');
  const bestCliMean = Math.max(...cliDs.map(h => h.mean3));
  assert.equal(((oursDs.mean3 / bestCliMean - 1) * 100).toFixed(1), '20.8');
  // Verify like-for-like cost & speed ratios against 7-CLI average and DeepSeek native dsh
  const cli7Cost = cliDs.reduce((acc, h) => acc + h.costUsd, 0) / 7;
  const cli7Wall = cliDs.reduce((acc, h) => acc + h.wallMin, 0) / 7;
  assert.equal((cli7Cost / oursDs.costUsd).toFixed(1), '4.4', '4.4x cheaper than 7-CLI mean');
  assert.equal((dshDs.costUsd / oursDs.costUsd).toFixed(1), '7.5', '7.5x cheaper than native dsh');
  assert.equal((cli7Wall / oursDs.wallMin).toFixed(1), '2.2', '2.2x quicker than 7-CLI mean');
  assert.equal((dshDs.wallMin / oursDs.wallMin).toFixed(1), '2.4', '2.4x quicker than native dsh');
});

const Explainers = require('./Explainers.jsx');
const { threeWayRows, repairRows } = require('./Charts.jsx');

test('per-benchmark view renders one source with its results anchor, repair chart and (EsoLang) the three-way chart and probe', () => {
  const d = data();
  d.sources[0].publishedTable = { caption: 'T', newLanguage: 'Best esoteric language', rows: [{ model: 'M1 xhigh', python: 100, firstTry: 2.5 }] };
  d.results.push(cell('esolang', 'm1', 'python', 8, 8, 8));
  d.results.filter(r => r.source === 'esolang').forEach(r => { r.paperModel = 'M1 xhigh'; });
  d.trainingProbe = { method: 'probe', models: [{ model: 'm1', name: 'M1', problems: 12, compiled: 1, solved: 0, withPrompt: 12, answer: 'no' }] };
  const eso = renderToStaticMarkup(React.createElement(ThirdPartyView, { data: d, source: 'esolang' }));
  assert.match(eso, /id="results"/);
  assert.match(eso, /Same problems, same model, three languages/);
  assert.match(eso, /What one repair turn buys/);
  assert.match(eso, /Is AILANG in the training data/);
  assert.doesNotMatch(eso, /PyLang/, 'the other source is not on this page');
  const py = renderToStaticMarkup(React.createElement(ThirdPartyView, { data: d, source: 'pylang' }));
  assert.match(py, /70% → 90%/, 'AILANG: 14/20 first try, 18/20 after one repair');
  assert.doesNotMatch(py, /three languages/, 'the three-way chart is EsoLang-only');
  const missing = renderToStaticMarkup(React.createElement(ThirdPartyView, { data: d, source: 'nope' }));
  assert.match(missing, /role="alert"/);
  const summary = renderToStaticMarkup(React.createElement(ThirdPartyView, { data: d, view: 'summary' }));
  assert.match(summary, /graded runs/);
  assert.doesNotMatch(summary, /AILANG, measured by us/);
});

test('three-way and repair rows come from the saved counts and drop noted cells', () => {
  const d = data();
  d.sources[0].publishedTable = { newLanguage: 'Best', rows: [{ model: 'P', python: 100, firstTry: 5 }] };
  const rows = modelRows([...d.results, cell('esolang', 'm1', 'python', 8, 8, 7)].map(r => r.source === 'esolang' ? { ...r, paperModel: 'P' } : r), 'esolang');
  const [g] = threeWayRows(d.sources[0], rows);
  assert.deepEqual(g.bars.map(b => b.v), [87.5, 5, 100]);
  const pr = modelRows(d.results, 'pylang');
  assert.deepEqual(repairRows(pr)[0].arms.map(a => [a.first, a.after]), [[70, 90], [95, 95]]);
  pr[0].python.note = 'x';
  assert.equal(repairRows(pr).length, 0);
});

test('explainers render every benchmark card, the matrix and each diagram', () => {
  const r = c => renderToStaticMarkup(React.createElement(c));
  const nav = renderToStaticMarkup(React.createElement(Explainers.BenchNav, { current: 'tessera' }));
  for (const b of Explainers.BENCHES) assert.match(nav, new RegExp(`href="${b.href}"`));
  assert.match(nav, /aria-current="page"/);
  assert.match(nav, /You are here/);
  assert.match(r(Explainers.BenchMatrix), /Main caveat/);
  assert.match(r(Explainers.EsolangLanguages), /Befunge-98[\s\S]*Whitespace[\s\S]*Unlambda[\s\S]*Shakespeare/);
  assert.match(r(Explainers.EsolangLanguages), /aria-selected="true"/);
  assert.match(r(Explainers.PylangLanguage), /print and len are the only built-ins/);
  const sys = r(Explainers.TesseraSystem);
  for (const p of ['P1', 'P8', 'Durable', 'Volatile']) assert.match(sys, new RegExp(p));
  const tapes = r(Explainers.TesseraTapes);
  for (const t of TESSERA_PILOT.tapes) assert.match(tapes, new RegExp(`>${t}<`));
  assert.match(r(Explainers.TesseraArms), /same unmodified gate/);
  const hero = renderToStaticMarkup(React.createElement(Explainers.BenchHero, { kicker: 'k', title: 'T', lead: 'l', stats: [{ value: '1', text: 'x', accent: true }] }));
  assert.match(hero, /href="\/docs\/benchmarks\/third-party"/);
  assert.match(hero, /style_heroStatAccent/);
});
