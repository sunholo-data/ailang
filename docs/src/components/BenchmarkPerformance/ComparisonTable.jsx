import React, { Fragment } from 'react';
import { scopeStats, isProvisional, undefeated, standing, MIN_CURRENT_RUNS, costMetric, timingMetric, modelName,
  percent, dollars, milliseconds, costLabels, timingLabels } from '../../lib/benchmarkEvidence.mjs';
import styles from './styles.module.css';

function Result({ stats }) {
  if (!stats) return <><span>—</span><small>Not measured</small></>;
  return <><strong>{percent(stats.rate)}</strong><small>{stats.passes != null ? `${stats.passes} / ${stats.runs} runs` : `${stats.runs} recorded runs`}</small>
    <div className={styles.meter} aria-hidden="true"><span style={{ width: `${stats.rate * 100}%` }} /></div></>;
}

const GROUP = {
  current: v => `Measured on ${v} — compare these`,
  thin: v => `Fewer than ${MIN_CURRENT_RUNS} runs on ${v} — too few to rank`,
  historical: () => 'Historical — measured only on older releases, not comparable with the groups above',
};

function Elo({ row, lang, st, all }) {
  const elo = row.ratings[lang];
  if (st === 'thin') return <><span>—</span><small>Too few runs to rate</small></>;
  if (st === 'historical') return elo != null
    ? <><span className={styles.historical}>{Math.round(elo)}</span><small>{all?.latestVersion || 'older release'}; not comparable</small></>
    : <><span>—</span><small>{all?.latestVersion || 'older release'}</small></>;
  if (elo != null) return <><strong>{Math.round(elo)}</strong><small>{lang} · all tasks</small></>;
  return undefeated(row, lang) ? <><span className={styles.badge}>Passed everything</span><small>Not rated: no failures to rate from</small></>
    : <><span>—</span><small>Not retained</small></>;
}

export default function ComparisonTable({ rows, scope, lang, sort, current, showPython, onSelect, selected }) {
  const cols = showPython && lang === 'ailang' ? 7 : 6;
  return <div className={styles.tableWrap}><table className={styles.table}>
    <caption className={styles.srOnly}>Saved results by model, grouped by how many runs each model has on the current release.</caption>
    <thead><tr><th scope="col">Model</th><th scope="col">ELO</th><th scope="col">{lang === 'ailang' ? 'AILANG' : 'Python'} passed</th>
      {cols === 7 && <th scope="col">Python reference</th>}<th scope="col">Cost / solved task</th><th scope="col">Timing</th><th scope="col">Measured on</th></tr></thead>
    <tbody>{rows.map((row, i) => {
      const stats = scopeStats(row, scope, lang), all = scopeStats(row, 'all', lang);
      const st = standing(row, lang, current), provisional = isProvisional(row, lang);
      const cost = costMetric(stats), timing = timingMetric(stats);
      const versions = Object.keys(stats?.versions || {});
      return <Fragment key={row.id}>
        {(i === 0 || standing(rows[i - 1], lang, current) !== st) && <tr className={styles.group}><th colSpan={cols}>
          {GROUP[st](current || 'the current release')}</th></tr>}
        <tr className={[selected === row.id ? styles.selected : '', st === 'historical' ? styles.historicalRow : ''].filter(Boolean).join(' ') || undefined}>
          <td><button type="button" className={styles.modelButton} onClick={() => onSelect(row.id)}>{modelName(row.model)}</button>
            <small>{row.harness === 'direct_api' ? 'Direct API' : row.harness === 'unknown' ? 'Harness not retained' : row.harness}</small>
            {provisional && <><span className={styles.badge}>Provisional{undefeated(row, lang) ? ' · undefeated' : ''}</span>
              <small>{all?.runs || 0} runs · {all?.coreCompleted?.length ?? 'Unknown'}/{row.requiredCoreIds.length || '?'} Core tasks</small></>}
          </td>
          <td><Elo row={row} lang={lang} st={st} all={all} /></td>
          <td><Result stats={stats} /></td>
          {cols === 7 && <td className={styles.python}><Result stats={scopeStats(row, scope, 'python')} /></td>}
          <td>{dollars(cost.value)}<small>{costLabels[cost.kind] || cost.kind}</small></td>
          <td>{milliseconds(timing.value)}<small>{timingLabels[timing.kind]}</small>{timing.samples != null && <small>{timing.samples} timing samples</small>}</td>
          <td>{stats?.lastRun ? stats.lastRun.slice(0, 10) : '—'}<small>{stats?.latestVersion || 'Version not retained'}</small>
            {versions.length > 1 && <small>Spans {versions.length} versions</small>}</td>
        </tr>
      </Fragment>;
    })}</tbody></table></div>;
}
