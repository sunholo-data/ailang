import test from 'node:test';
import assert from 'node:assert/strict';
import { evidenceRows, scopeStats, sortRows, isProvisional, costMetric, timingMetric, currentVersion, standing } from './benchmarkEvidence.mjs';

const stats = (runs, passes, core = []) => ({ runs, passes, benchmarks: core, coreCompleted: core,
  versions: {}, costs: {}, timing: {}, outcomes: {} });
const latest = () => ({ benchmarkEvidence: { schemaVersion: 1, requiredCoreIds: ['c1', 'c2'], rows: [
  { id: 'argon', model: 'gemini-4-argon', mode: 'standard', harness: 'direct_api', scopes: { all: { ailang: stats(49, 49, ['c1', 'c2']) } } },
  { id: 'astra', model: 'gpt6-astra', mode: 'standard', harness: 'direct_api', scopes: { all: { ailang: stats(3, 3) } } },
  { id: 'rated', model: 'rated', mode: 'standard', harness: 'direct_api', scopes: { all: { ailang: stats(10, 9, ['c1','c2']), python: stats(5, 0) } } },
  { id: 'agent', model: 'gemini-agents-argon', mode: 'agent', harness: 'gemini_agents', scopes: { all: { ailang: stats(2, 2) } } },
] }, ratings: { standard: { byLang: { ailang: { models: [{ id: 'rated', elo: 2500 }] } } } } });

// Rows measured on the current release with enough runs are ranked together; a small
// perfect sample (3/3) or a rating from an older release must never sort above them.
const onVersion = (s, versions, lastRun) => ({ ...s, versions, latestVersion: Object.keys(versions).pop(), lastRun });
test('ranks only models with enough runs on the current release together; small and old samples go apart', () => {
  const fixture = latest(), rows0 = fixture.benchmarkEvidence.rows;
  rows0[0].scopes.all.ailang = onVersion(stats(49, 49, ['c1', 'c2']), { v2: 49 }, '2026-12-03');
  rows0[1].scopes.all.ailang = onVersion(stats(3, 3), { v2: 3 }, '2026-12-02');
  rows0[2].scopes.all.ailang = onVersion(stats(25, 24, ['c1', 'c2']), { v2: 25 }, '2026-12-03');
  rows0.push({ id: 'old', model: 'gpt6-old', mode: 'standard', harness: 'direct_api',
    scopes: { all: { ailang: onVersion(stats(30, 30), { v1: 30 }, '2026-09-01') } } });
  fixture.ratings.standard.byLang.ailang.models.push({ id: 'gpt6-old', elo: 2900 });
  const rows = evidenceRows(fixture).filter(r => r.mode === 'standard');
  const current = currentVersion(rows, 'ailang');
  assert.equal(current, 'v2', 'current = release of the most recently run row');
  assert.deepEqual(rows.map(r => standing(r, 'ailang', current)), ['current', 'thin', 'current', 'historical']);
  for (const sort of ['rate', 'elo', 'cost', 'name']) {
    assert.deepEqual(sortRows(rows, { sort, lang: 'ailang', current }).map(r => r.id).slice(2), ['astra', 'old'],
      `${sort}: the 3-run sample and the old 2900 rating stay below the current group`);
  }
  assert.deepEqual(sortRows(rows, { sort: 'rate', lang: 'ailang', current }).map(r => r.id), ['argon', 'rated', 'astra', 'old']);
  assert.equal(isProvisional(rows[0], 'ailang'), false);
  assert.equal(isProvisional(rows[1], 'ailang'), true);
  assert.equal(scopeStats(rows[2], 'all', 'python').rate, 0);
});

test('cost sorting is independent and cost/timing preserve scope and kind', () => {
  const fixture = latest();
  fixture.benchmarkEvidence.rows[0].scopes.all.ailang.costs = { unknown: { runs: 49, complete: true, perSuccessUsd: .07 } };
  fixture.benchmarkEvidence.rows[2].scopes.all.ailang.costs = { 'free-local': { runs: 10, complete: true, perSuccessUsd: 0 } };
  const rows = evidenceRows(fixture).filter(r => r.mode === 'standard');
  assert.equal(sortRows(rows, { sort: 'cost', lang: 'ailang', scope: 'all' })[0].id, 'rated');
  assert.equal(costMetric(scopeStats(rows[0], 'core', 'ailang')).value, null);
  const s = scopeStats(rows[0], 'all', 'ailang');
  assert.equal(costMetric(s).kind, 'unknown');
  s.timing = { recorded_duration: { samples: 49, medianMs: 43 } };
  assert.equal(timingMetric(s).kind, 'recorded_duration');
  s.costs.metered = { runs: 1, complete: true, perSuccessUsd: .1 };
  assert.equal(costMetric(s).value, null, 'mixed cost categories are not one price');
});

test('legacy single-language rows stay visible without borrowing pooled metrics', () => {
  const rows = evidenceRows({ models: { argon: { aggregates: { zeroShotSuccess: .9, totalCostUSD: 10 },
    languages: { ailang: { totalRuns: 49, successRate: 1 } } } }, tiers: {}, benchmarks: {} });
  assert.equal(rows.length, 1);
  assert.equal(scopeStats(rows[0], 'all', 'ailang').passes, 49);
  assert.equal(costMetric(scopeStats(rows[0], 'all', 'ailang')).value, null);
  assert.equal(scopeStats(rows[0], 'all', 'ailang').firstAttemptPasses, null);
  assert.equal(rows[0].legacy, true);
});

test('ratings are not borrowed between modes or multiple harness identities', () => {
  const fixture = latest();
  const duplicate = structuredClone(fixture.benchmarkEvidence.rows[2]);
  duplicate.id = 'rated-other'; duplicate.harness = 'other';
  fixture.benchmarkEvidence.rows.push(duplicate);
  const rows = evidenceRows(fixture);
  assert.equal(rows.find(r => r.id === 'rated').ratings.ailang, undefined);
  assert.equal(rows.find(r => r.id === 'agent').ratings.ailang, undefined);
});

test('legacy gallery agent coverage cannot certify direct-model Core coverage', () => {
  const rows = evidenceRows({ models: { astra: { agentStats: { runs: 30 },
    languages: { ailang: { totalRuns: 3, successRate: 1, agentRuns: 30, agentSuccessRate: .97 } } } },
    benchmarks: { core_task: { tier: 'core', modelStats: { astra: { ailang: { runs: 1 } } } } } });
  const direct = rows.find(r => r.mode === 'standard');
  assert.equal(scopeStats(direct, 'all', 'ailang').coreCompleted, null);
  assert.equal(isProvisional(direct, 'ailang'), true);
});

test('unsupported additive schema errors visibly rather than guessing', () => {
  assert.throws(() => evidenceRows({ benchmarkEvidence: { schemaVersion: 99 } }), /Unsupported/);
});
