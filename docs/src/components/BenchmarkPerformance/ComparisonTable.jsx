import React, { Fragment } from 'react';
import { scopeStats, isProvisional, undefeated, standing, MIN_CURRENT_RUNS, costMetric, modelName,
  percent, dollars, costLabels } from '../../lib/benchmarkEvidence.mjs';
import styles from './styles.module.css';

// Three columns: who, how often they passed (Python as a tick on the same bar),
// what a solved task cost. ELO, timing, versions and tokens live in the detail
// drawer a model's name opens; ELO also has its own page.

const GROUP = {
  current: v => `Measured on ${v} — compare these`,
  thin: v => `Fewer than ${MIN_CURRENT_RUNS} runs on ${v} — too few to rank`,
  historical: () => 'Historical — measured only on older releases, not comparable with the groups above',
};

function PassBar({ stats, python, lang }) {
  if (!stats) return <><span>—</span><small>Not measured</small></>;
  return <div className={styles.passCell}>
    <div className={styles.passHead}><strong>{percent(stats.rate)}</strong>
      <small>{stats.passes != null ? `${stats.passes} / ${stats.runs} runs` : `${stats.runs} recorded runs`}</small></div>
    <div className={styles.track} aria-hidden="true">
      <span className={lang === 'python' ? styles.fillPython : styles.fill} style={{ width: `${stats.rate * 100}%` }} />
      {python && <i className={styles.pyTick} style={{ left: `calc(${python.rate * 100}% - 1px)` }} />}
    </div>
    {lang === 'ailang' && (python
      ? <small className={styles.pyLabel}><i className={styles.pySwatch} aria-hidden="true" />Python {percent(python.rate)} · {python.passes != null ? `${python.passes} / ${python.runs}` : `${python.runs} runs`}</small>
      : <small>Python not measured</small>)}
  </div>;
}

function CostBar({ stats, max }) {
  const cost = costMetric(stats);
  const v = cost.value;
  return <div className={styles.costCell}>
    <strong>{dollars(v)}</strong>
    {Number.isFinite(v) && v > 0 && max > 0 && <div className={styles.costTrack} aria-hidden="true"><span style={{ width: `${Math.max(2, 100 * v / max)}%` }} /></div>}
    <small>{costLabels[cost.kind] || cost.kind}</small>
  </div>;
}

export default function ComparisonTable({ rows, scope, lang, current, onSelect, selected }) {
  const stats = rows.map(r => scopeStats(r, scope, lang));
  const max = Math.max(0, ...stats.map(s => costMetric(s).value).filter(Number.isFinite));
  return <div className={styles.tableWrap}><table className={styles.table}>
    <caption className={styles.srOnly}>Saved results by model, grouped by how many runs each model has on the current release.</caption>
    <thead><tr><th scope="col">Model</th><th scope="col">{lang === 'ailang' ? 'AILANG passed (Python marked)' : 'Python passed'}</th>
      <th scope="col">Cost per solved task</th></tr></thead>
    <tbody>{rows.map((row, i) => {
      const s = stats[i], all = scopeStats(row, 'all', lang);
      const st = standing(row, lang, current), provisional = isProvisional(row, lang);
      const releases = Object.keys(s?.versions || {}).length;
      return <Fragment key={row.id}>
        {(i === 0 || standing(rows[i - 1], lang, current) !== st) && <tr className={styles.group}><th colSpan={3}>
          {GROUP[st](current || 'the current release')}</th></tr>}
        <tr className={[selected === row.id ? styles.selected : '', st === 'historical' ? styles.historicalRow : ''].filter(Boolean).join(' ') || undefined}>
          <td><button type="button" className={styles.modelButton} onClick={() => onSelect(row.id)}>{modelName(row.model)}</button>
            <small>{row.harness === 'direct_api' ? 'Direct API' : row.harness === 'unknown' ? 'Harness not retained' : row.harness}
              {st === 'historical' && ` · last measured ${s?.latestVersion || 'on an older release'}`}
              {st !== 'historical' && releases > 1 && ` · runs from ${releases} releases`}</small>
            {provisional && <span className={styles.badge} title={`${all?.runs || 0} runs · ${all?.coreCompleted?.length ?? 'unknown'}/${row.requiredCoreIds.length || '?'} Core tasks covered`}>
              Provisional{undefeated(row, lang) ? ' · passed everything' : ''}</span>}
          </td>
          <td><PassBar stats={s} lang={lang} python={lang === 'ailang' ? scopeStats(row, scope, 'python') : null} /></td>
          <td><CostBar stats={s} max={max} /></td>
        </tr>
      </Fragment>;
    })}</tbody></table></div>;
}
