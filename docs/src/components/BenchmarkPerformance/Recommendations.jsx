import React from 'react';
import styles from './styles.module.css';

// "Which model to use": the `recommendations` block that the dashboard publisher
// computes from the saved results (internal/eval_analysis/recommendations.go).
// Nothing here decides anything; it only shows the computed picks and their numbers.

const HARNESS = { claude: 'Claude Code', codex: 'Codex', agy: 'agy', pi: 'pi', opencode: 'opencode', motoko: 'motoko' };
const BASIS = { metered: 'API price', 'list-price-equivalent': 'list price; run on a subscription', 'free-local': 'local', unknown: 'cost not recorded' };

const pct = p => `${Math.round(p.passRate * 100)}%`;
const usd = v => v == null ? '—' : v < 0.01 ? `$${v.toFixed(4)}` : `$${v.toFixed(3)}`;
const secs = ms => ms == null ? null : ms < 10000 ? `${(ms / 1000).toFixed(1)} s` : `${Math.round(ms / 1000)} s`;

function Pick({ role, pick, hint }) {
  if (!pick) return null;
  const via = pick.harness && pick.harness !== 'direct_api' ? ` via ${HARNESS[pick.harness] || pick.harness}` : '';
  const time = secs(pick.medianMsToPass);
  return <div className={styles.recPick}>
    <span className={styles.recRole}>{role}</span>
    <strong>{pick.model}{via}</strong>
    <span>{pick.passes}/{pick.runs} passed ({pct(pick)}) · {usd(pick.costPerSuccessUsd)} per solved task
      {time && ` · ${time} median`}{pick.medianTurns != null && ` · ${pick.medianTurns} turns`}</span>
    <small>{hint} Cost: {BASIS[pick.costBasis] || pick.costBasis}.</small>
  </div>;
}

function UseCase({ uc }) {
  const same = (a, b) => a && b && a.model === b.model && a.harness === b.harness;
  return <article className={styles.recCard}>
    <h3>{uc.title}</h3>
    <p className={styles.recWork}>{uc.realWork}</p>
    {uc.compared.length === 0
      ? <p role="status" className={styles.note}>No model has enough runs on {uc.version || 'the current release'} yet.</p>
      : <>
        <Pick role="Strongest" pick={uc.strongest} hint="Highest pass rate." />
        {!same(uc.value, uc.strongest) && <Pick role="Best value" pick={uc.value} hint="Cheapest per solved task within 5 points of the strongest." />}
        {same(uc.value, uc.strongest) && <p className={styles.recSame}>Also the best value.</p>}
        {uc.fastest && !same(uc.fastest, uc.value) && !same(uc.fastest, uc.strongest) &&
          <Pick role="Fastest" pick={uc.fastest} hint="Quickest median time to a pass within 5 points of the strongest." />}
        {uc.fastest && (same(uc.fastest, uc.value) || same(uc.fastest, uc.strongest)) &&
          <p className={styles.recSame}>Fastest: {uc.fastest.model} ({secs(uc.fastest.medianMsToPass)} median).</p>}
      </>}
    <small className={styles.recMeta}>{uc.compared.length} models compared on {uc.version || 'the current release'}
      {uc.excluded.length > 0 && <>; not compared: {uc.excluded.map(x => `${x.model} (${x.reason})`).join(', ')}</>}.</small>
  </article>;
}

export default function Recommendations({ latest }) {
  const rec = latest && latest.recommendations;
  if (!rec || !Array.isArray(rec.useCases) || rec.useCases.length === 0) return null;
  return <section id="which-model" className={styles.section}>
    <h2>Which model to use</h2>
    <p className={styles.note}>Computed from the saved results each time this page is published. {rec.rules}</p>
    <div className={styles.recGrid}>{rec.useCases.map(uc => <UseCase key={uc.id} uc={uc} />)}</div>
    {Array.isArray(rec.tiers) && rec.tiers.length > 0 && <details className={styles.definitions}>
      <summary>What the task tiers mean in real AILANG work</summary>
      <div className={styles.tableWrap}><table className={styles.table}>
        <thead><tr><th>Tier</th><th>Real work it stands for</th><th>Examples from the suite</th></tr></thead>
        <tbody>{rec.tiers.map(t => <tr key={t.tier}><td>{t.tier}</td><td>{t.realWork}</td><td>{t.examples}</td></tr>)}</tbody>
      </table></div>
    </details>}
  </section>;
}
