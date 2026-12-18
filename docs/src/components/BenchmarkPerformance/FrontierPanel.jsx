import React from 'react';
import { pickName } from './Headline';
import styles from './styles.module.css';

// The hardest tasks, every model, task by task: latest.json `frontierPanels`,
// computed each publish (internal/eval_analysis/frontier_panel.go). Flagships run
// only these tasks (curation ruling D3, 2026-12-03), so this is the only place
// they appear. It shows what each model did; with a handful of tasks it is not a
// ranking, and nothing here computes one.

export const panelFor = (latest, mode) => (latest?.frontierPanels || []).find(p => p.mode === mode) || null;
export const rowKey = (model, harness) => `${model}\u0000${harness}`;

// model+harness keys measured only on the frontier tasks in this mode.
export function frontierOnlyKeys(latest, mode) {
  const p = panelFor(latest, mode);
  return new Set((p?.models || []).filter(m => m.frontierOnly).map(m => rowKey(m.model, m.harness)));
}

function Mark({ c, small }) {
  if (!c || !c.runs) return <span className={styles.cellNone}>—<span className={styles.srOnly}>not run</span></span>;
  const label = c.runs === 1 ? (c.passes ? '✓' : '✗') : `${c.passes}/${c.runs}`;
  const word = c.runs === 1 ? (c.passes ? 'passed' : 'failed') : `${c.passes} of ${c.runs} passed`;
  return <span className={[c.passes === c.runs ? styles.cellPass : c.passes === 0 ? styles.cellFail : '', small ? styles.cellSmall : ''].join(' ')} title={word}>
    {label}<span className={styles.srOnly}> {word}</span></span>;
}

const total = (m, lang, benches) => benches.reduce((a, b) => {
  const c = m.cells[b]?.[lang];
  return c ? { runs: a.runs + c.runs, passes: a.passes + c.passes } : a;
}, { runs: 0, passes: 0 });

export default function FrontierPanel({ panel }) {
  if (!panel || panel.models.length === 0) return null;
  const { benchmarks: b, models } = panel;
  const flagships = models.filter(m => m.frontierOnly);
  const share = b.length > 0 ? Math.round(100 / b.length) : null;
  return <section id="frontier-tasks" className={styles.section}>
    <h2 className={styles.h2}>Frontier tasks, task by task</h2>
    <p className={styles.vizSub}>{panel.tiers.join(' and ')} tier · {panel.version} · AILANG, with Python beneath · {b.length} tasks, so one task is {share} points: this shows what each model did, not a ranking</p>
    <div className={styles.tableWrap}><table className={styles.table}>
      <caption className={styles.srOnly}>Each model's result on every frontier task on {panel.version}, in AILANG and Python.</caption>
      <thead><tr><th scope="col">Model</th>
        {b.map(id => <th scope="col" key={id}><a href={`/docs/benchmarks/gallery#bench-${encodeURIComponent(id)}`}>{id.replaceAll('_', ' ')}</a></th>)}
        <th scope="col">Frontier total</th><th scope="col">Every other tier, AILANG</th></tr></thead>
      <tbody>{models.map(m => {
        const a = total(m, 'ailang', b), p = total(m, 'python', b);
        return <tr key={rowKey(m.model, m.harness)}>
          <td><strong>{pickName(m)}</strong>{m.frontierOnly && <span className={styles.badge}>Flagship · frontier tasks only</span>}</td>
          {b.map(id => <td key={id} className={styles.markCell}><Mark c={m.cells[id]?.ailang} /><Mark c={m.cells[id]?.python} small /></td>)}
          <td><strong>{a.passes}/{a.runs}</strong><small>Python {p.runs ? `${p.passes}/${p.runs}` : 'not run'}</small></td>
          <td>{m.frontierOnly
            ? <span className={styles.assumed}>Not run · assumed to pass</span>
            : <>{m.lower.passes}/{m.lower.runs}<small>measured</small></>}</td>
        </tr>;
      })}</tbody>
    </table></div>
    {flagships.length > 0 && <p className={styles.note}>Flagships run only these tasks, to avoid paying for passes we already expect; they are left out of the rankings above.
      "Assumed to pass" is an assumption, not a measurement: in earlier releases every flagship run on a task that all the weaker models passed also passed
      (106 of 106, before v1.0.0-rc.3). Telling the strongest models apart needs harder tasks than these.</p>}
  </section>;
}
