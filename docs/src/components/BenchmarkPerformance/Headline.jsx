import React from 'react';
import { modelName } from '../../lib/benchmarkEvidence.mjs';
import styles from './styles.module.css';

// The top of the page: three numbers, and every job's picks in one table. All of
// it comes from the `recommendations` block the dashboard publisher computes from
// current-release runs (internal/eval_analysis/recommendations.go). Nothing here
// picks a model; it lays out the published picks and their numbers.

const HARNESS = { claude: 'Claude Code', codex: 'Codex', agy: 'agy', pi: 'pi', opencode: 'opencode', motoko: 'motoko' };
export const pickName = p => `${modelName(p.model)}${p.harness && p.harness !== 'direct_api' ? ` via ${HARNESS[p.harness] || p.harness}` : ''}`;
export const rate = p => `${Math.round(p.passRate * 100)}%`;
// Two significant figures: $0.22, $0.013, $0.0016.
export const usd = v => Number.isFinite(v) ? `$${Number(v.toPrecision(2))}` : '—';
export const secs = ms => Number.isFinite(ms) ? ms < 10000 ? `${(ms / 1000).toFixed(1)} s` : `${Math.round(ms / 1000)} s` : null;
const same = (a, b) => a && b && a.model === b.model && a.harness === b.harness;

export function useCasesFor(latest, mode) {
  const all = latest?.recommendations?.useCases;
  return Array.isArray(all) ? all.filter(u => u.mode === mode) : [];
}

// AILANG minus Python pass rate for each model that has both, in the same mode on
// the same release. Points, rounded; the median is the headline.
export function languageGap(ailangUC, pythonUC) {
  if (!ailangUC || !pythonUC || ailangUC.version !== pythonUC.version) return null;
  const pairs = ailangUC.compared.map(a => {
    const p = pythonUC.compared.find(x => same(x, a));
    return p && { model: a.model, ailang: a.passRate, python: p.passRate, gap: Math.round(100 * (a.passRate - p.passRate)) };
  }).filter(Boolean);
  if (pairs.length === 0) return null;
  const gaps = pairs.map(p => p.gap).sort((x, y) => x - y), mid = Math.floor(gaps.length / 2);
  const median = gaps.length % 2 ? gaps[mid] : Math.round((gaps[mid - 1] + gaps[mid]) / 2);
  return { pairs, median, ahead: gaps.filter(g => g > 0).length, level: gaps.filter(g => g === 0).length,
    behind: gaps.filter(g => g < 0).length, version: ailangUC.version };
}

const signed = n => (n > 0 ? `+${n}` : `${n}`);

function Tile({ role, big, name, children }) {
  return <div className={styles.tile}>
    <span className={styles.tileRole}>{role}</span>
    <div className={styles.tileBig}>{big}</div>
    {name && <strong className={styles.tileName}>{name}</strong>}
    <p>{children}</p>
  </div>;
}

export function HeadlineTiles({ latest, mode }) {
  if (!Array.isArray(latest?.recommendations?.useCases)) return null; // older snapshots have no picks
  const cases = useCasesFor(latest, mode);
  const primary = cases.find(u => u.lang === 'ailang' && u.compared.length > 0);
  if (!primary) return <p role="status" className={styles.notice}>No model has enough runs on the current release in this mode yet.</p>;
  const { strongest: s, value: v, fastest: f } = primary;
  const gap = languageGap(primary, cases.find(u => u.lang === 'python' && u.compared.length > 0));
  const times = s && v && Number.isFinite(s.costPerSuccessUsd) && Number.isFinite(v.costPerSuccessUsd) && v.costPerSuccessUsd > 0
    ? Math.round(s.costPerSuccessUsd / v.costPerSuccessUsd) : null;
  return <div className={styles.tiles}>
    {s && <Tile role="Strongest, fully measured" big={rate(s)} name={pickName(s)}>
      {s.passes} of {s.runs} runs passed · {usd(s.costPerSuccessUsd)} per solved task</Tile>}
    {v && !same(v, s) && <Tile role="Best value" big={usd(v.costPerSuccessUsd)} name={pickName(v)}>
      per solved task · {rate(v)} passed{times > 1 && <> · <strong>{times}× cheaper</strong> than the strongest</>}</Tile>}
    {v && same(v, s) && <Tile role="Best value" big={usd(v.costPerSuccessUsd)} name={pickName(v)}>
      The strongest is also the cheapest per solved task.</Tile>}
    {gap ? <Tile role="AILANG vs Python" big={`${signed(gap.median)} points`}>
      Median AILANG minus Python pass rate for the same {gap.pairs.length} models on this release. AILANG ahead for {gap.ahead},
      {gap.level > 0 && ` level for ${gap.level},`} behind for {gap.behind}.</Tile>
      : f && <Tile role="Fastest" big={secs(f.medianMsToPass)} name={pickName(f)}>
        median time to a passing solution · {rate(f)} passed</Tile>}
  </div>;
}

// Every job, all modes: the picks in one table instead of a card per job.
export function JobsTable({ latest }) {
  const rec = latest?.recommendations;
  if (!rec || !Array.isArray(rec.useCases) || rec.useCases.length === 0) return null;
  const pick = p => p ? <><strong>{pickName(p)}</strong><small>{rate(p)} · {usd(p.costPerSuccessUsd)} per solved task</small></> : '—';
  const excluded = new Map();
  rec.useCases.forEach(u => u.excluded.forEach(x => {
    const reason = x.reason.split(':')[0];
    if (!excluded.has(reason)) excluded.set(reason, new Set());
    excluded.get(reason).add(modelName(x.model));
  }));
  return <>
    <div className={styles.tableWrap}><table className={styles.table}>
      <caption className={styles.srOnly}>Recommended models for each job, computed from current-release runs.</caption>
      <thead><tr><th scope="col">Job</th><th scope="col">Strongest</th><th scope="col">Best value</th><th scope="col">Fastest</th><th scope="col">Compared</th></tr></thead>
      <tbody>{rec.useCases.map(u => <tr key={u.id}>
        <td><strong>{u.title}</strong><small>{u.realWork}</small></td>
        {u.compared.length === 0 ? <td colSpan={3}>No model has enough runs on {u.version || 'the current release'} yet.</td> : <>
          <td>{pick(u.strongest)}</td>
          <td>{same(u.value, u.strongest) ? <small>Same as the strongest</small> : pick(u.value)}</td>
          <td>{u.fastest ? <><strong>{pickName(u.fastest)}</strong><small>{secs(u.fastest.medianMsToPass)} median</small></> : <small>Not timed in this mode</small>}</td>
        </>}
        <td>{u.compared.length} models<small>{u.version}</small></td>
      </tr>)}</tbody>
    </table></div>
    {excluded.size > 0 && <p className={styles.note}>Not compared: {Array.from(excluded.entries()).map(([reason, models]) =>
      `${Array.from(models).join(', ')} (${reason})`).join('; ')}. Local models have <a href="/docs/benchmarks/os-model-leaderboard">their own leaderboard</a>.</p>}
  </>;
}
