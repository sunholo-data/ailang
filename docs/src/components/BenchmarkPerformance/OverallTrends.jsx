import React, { useMemo, useState } from 'react';
import { LineChart, Line, XAxis, YAxis, CartesianGrid, Tooltip, ResponsiveContainer, ReferenceLine } from 'recharts';
import { historyPoints } from '../../lib/benchmarkHistory.mjs';
import styles from './styles.module.css';

// One chart: AILANG and Python pass rates across release snapshots, with changes
// to the benchmark suite marked where they happened. Model ELO over releases is on
// the ELO page (EloHistory). Colours: categorical slots 1 and 2.

const AILANG = 'var(--series-ailang)', PYTHON = 'var(--series-python)';
const value = n => n == null ? 'not retained' : `${n.toFixed(1)}%`;

function Tip({ active, payload }) {
  const p = active && payload?.[0]?.payload;
  if (!p) return null;
  return <div className={styles.tooltip}>
    <strong>{p.version}</strong> <span>{p.published?.slice(0, 10) || ''}</span>
    <div><i style={{ background: AILANG }} />AILANG {value(p.ailang)} <small>({p.ailangRuns ?? '?'} runs)</small></div>
    <div><i style={{ background: PYTHON }} />Python {value(p.python)} <small>({p.pythonRuns ?? '?'} runs)</small></div>
    <small>{p.modelCount} models{p.taskCount != null && ` · ${p.taskCount} tasks`}</small>
    {p.events.map((e, i) => <small key={i} className={styles.tipEvent}>Suite change: {e.label}</small>)}
  </div>;
}

export default function OverallTrends({ latest }) {
  const [scope, setScope] = useState('core'), [range, setRange] = useState('all');
  const points = useMemo(() => historyPoints(latest, scope, range), [latest, scope, range]);
  if (!points.length) return <p className={styles.notice}>No saved release history in this snapshot.</p>;
  const marked = points.filter(p => p.events.length > 0);
  const last = points[points.length - 1];
  return <section id="trends" className={styles.section}>
    <div className={styles.trendHead}><div><h2>AILANG and Python over releases</h2>
      <p>Direct model · share of saved runs that passed · latest {last.version}: AILANG <b>{value(last.ailang)}</b>, Python <b>{value(last.python)}</b></p></div>
      <div className={styles.trendControls}><label>Tasks<select value={scope} onChange={e => setScope(e.target.value)}>{['core', 'all', 'stretch', 'frontier'].map(t => <option key={t} value={t}>{t === 'all' ? 'All measured tasks' : t}</option>)}</select></label>
        <label>History<select value={range} onChange={e => setRange(e.target.value)}><option value="all">Full history</option><option value="recent">Recent 20 snapshots</option></select></label></div></div>
    <div className={styles.legend}><span><i style={{ borderColor: AILANG }} />AILANG</span><span><i style={{ borderColor: PYTHON, borderTopStyle: 'dashed' }} />Python</span>
      {marked.length > 0 && <span><i className={styles.eventSwatch} />Benchmark suite changed ({marked.length})</span>}</div>
    <div className={styles.seriesScope} role="img" aria-label={`AILANG and Python pass rates over ${points.length} release snapshots; latest ${last.version}: AILANG ${value(last.ailang)}, Python ${value(last.python)}.`}>
      <ResponsiveContainer width="100%" height={280}><LineChart data={points} margin={{ top: 8, right: 16, bottom: 8, left: -14 }}>
        <CartesianGrid stroke="var(--ifm-color-emphasis-300)" vertical={false} />
        <XAxis dataKey="version" minTickGap={40} tick={{ fontSize: 11, fill: 'var(--ifm-color-emphasis-700)' }} />
        <YAxis domain={[0, 100]} tickFormatter={n => `${n}%`} tick={{ fontSize: 11, fill: 'var(--ifm-color-emphasis-700)' }} />
        {marked.map(p => <ReferenceLine key={p.version} x={p.version} stroke="var(--ifm-color-emphasis-500)" strokeDasharray="2 3" />)}
        <Tooltip content={<Tip />} />
        <Line dataKey="ailang" name="AILANG" stroke={AILANG} dot={false} strokeWidth={2} connectNulls={false} isAnimationActive={false} />
        <Line dataKey="python" name="Python" stroke={PYTHON} strokeDasharray="6 4" dot={false} strokeWidth={2} connectNulls={false} isAnimationActive={false} />
      </LineChart></ResponsiveContainer></div>
    <p className={styles.note}>The models and tasks behind each snapshot vary, so this line describes the saved results, not language progress alone. <a href="#how-to-read">How to read it</a>.</p>
  </section>;
}
