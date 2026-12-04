import React, { useEffect, useMemo, useState } from 'react';
import { LineChart, Line, XAxis, YAxis, CartesianGrid, Tooltip, ResponsiveContainer } from 'recharts';
import { benchmarkFetch } from '../../lib/benchmarkFetch';
import { historyPoints, eloSeries } from '../../lib/benchmarkHistory.mjs';
import { modelName } from '../../lib/benchmarkEvidence.mjs';
import styles from '../BenchmarkPerformance/styles.module.css';

// Model ELO across release snapshots, moved here from the model leaderboard.
// A change of anchor breaks a line (eloSeries), so ratings fitted against
// different anchors are never joined.

const COLORS = ['var(--sunholo-blue)', 'var(--ifm-color-primary)', 'var(--sunholo-teal)', 'var(--sunholo-purple)', 'var(--ifm-color-emphasis-700)', 'var(--sunholo-orange)'];
const DASHES = ['', '6 3', '2 4', '8 3 2 3', '4 4', '10 3'];

export function EloHistoryView({ latest }) {
  const [range, setRange] = useState('all');
  const available = useMemo(() => Array.from(new Set((latest.history || []).flatMap(h => Object.keys(h.ratings?.models || {})))).sort(), [latest]);
  const [chosen, setChosen] = useState(() => {
    const defaults = ['gemini-3-1-pro', 'gpt5-6-sol', 'or-glm-5-2', 'claude-opus-5-5'].filter(m => available.includes(m));
    return defaults.length ? defaults : available.slice(0, 4);
  });
  const points = useMemo(() => historyPoints(latest, 'all', range), [latest, range]);
  const elo = useMemo(() => eloSeries(points, chosen), [points, chosen.join('|')]);
  if (!points.length) return null;
  return <section id="elo-over-releases" className={styles.section}>
    <div className={styles.trendHead}><div><h2>Model ELO over releases</h2><p>Direct model · all tasks · a line breaks where the rating anchor changed</p></div>
      <div className={styles.trendControls}><label>History<select value={range} onChange={e => setRange(e.target.value)}><option value="all">Full history</option><option value="recent">Recent 20 snapshots</option></select></label></div></div>
    <div className={styles.legend}>{chosen.map((m, i) => <span key={m}><i style={{ borderColor: COLORS[i % COLORS.length], borderTopStyle: i % 2 ? 'dashed' : 'solid' }} />{modelName(m)}</span>)}</div>
    <div role="img" aria-label="Historical model ELO ratings. Missing observations and anchor changes break each line.">
      <ResponsiveContainer width="100%" height={280}><LineChart data={elo.data} margin={{ top: 8, right: 16, bottom: 8, left: -6 }}>
        <CartesianGrid stroke="var(--ifm-color-emphasis-300)" vertical={false} />
        <XAxis dataKey="version" minTickGap={40} tick={{ fontSize: 11, fill: 'var(--ifm-color-emphasis-700)' }} />
        <YAxis domain={['auto', 'auto']} tick={{ fontSize: 11, fill: 'var(--ifm-color-emphasis-700)' }} />
        <Tooltip formatter={v => Math.round(v)} />
        {elo.series.map(s => { const i = chosen.indexOf(s.model); return <Line key={s.key} dataKey={s.key} name={modelName(s.model)} stroke={COLORS[i % COLORS.length]} strokeDasharray={DASHES[i % DASHES.length]} dot={false} strokeWidth={2} connectNulls={false} isAnimationActive={false} />; })}
      </LineChart></ResponsiveContainer></div>
    <details className={styles.modelChoices}><summary>Choose models (up to six)</summary><div>{available.map(m => <label key={m}><input type="checkbox" checked={chosen.includes(m)} onChange={() => setChosen(prev =>
      prev.includes(m) ? prev.filter(x => x !== m) : prev.length < 6 ? [...prev, m] : prev)} />{modelName(m)}</label>)}</div></details>
    <details className={styles.definitions}><summary>Fixed-panel language-direction evidence</summary>
      {points.some(p => p.direction != null) ? <div className={styles.tableWrap}><table className={styles.table}><thead><tr><th>Snapshot</th><th>Direction index (lower is easier)</th><th>Panel / anchor</th><th>Trials</th></tr></thead>
        <tbody>{points.filter(p => p.direction != null).map(p => <tr key={p.version}><td>{p.version}</td><td>{p.direction}</td><td>{p.panel || 'Not retained'} / {p.anchor}</td><td>{p.directionTrials ?? 'Not retained'}</td></tr>)}</tbody></table></div>
        : <p>No fixed-panel direction index was retained in these snapshots. The historical mix is not a controlled measure of language improvement alone.</p>}</details>
  </section>;
}

export default function EloHistory() {
  const [latest, setLatest] = useState(null), [error, setError] = useState(null);
  useEffect(() => {
    let live = true;
    benchmarkFetch('latest.json').then(r => { if (!r.ok) throw new Error(`request failed (${r.status})`); return r.json(); })
      .then(d => { if (live) setLatest(d); }).catch(e => { if (live) setError(e.message); });
    return () => { live = false; };
  }, []);
  if (error) return <p role="alert">Could not load the rating history: {error}. Reload to retry.</p>;
  if (!latest) return <p role="status">Loading rating history…</p>;
  return <div className={styles.page}><EloHistoryView latest={latest} /></div>;
}
