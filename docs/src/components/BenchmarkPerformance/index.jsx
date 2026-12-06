import React, { useEffect, useMemo, useState } from 'react';
import { benchmarkFetchWithSource } from '../../lib/benchmarkFetch';
import { evidenceRows, scopeStats, sortRows, currentVersion } from '../../lib/benchmarkEvidence.mjs';
import ComparisonTable from './ComparisonTable';
import OverallTrends from './OverallTrends';
import EvidenceDetail from './EvidenceDetail';
import CostChart from './CostChart';
import { HeadlineTiles, JobsTable, pickName, useCasesFor } from './Headline';
import { HowToRead, SavedSnapshots } from './Footer';
import FrontierPanel, { frontierOnlyKeys, panelFor, rowKey } from './FrontierPanel';
import styles from './styles.module.css';

export default function BenchmarkPerformance() {
  const [snapshot, setSnapshot] = useState(null), [error, setError] = useState(null);
  useEffect(() => {
    let active = true;
    benchmarkFetchWithSource('latest.json').then(async ({ response, source }) => {
      if (!response.ok) throw new Error(`Benchmark data request failed (${response.status})`);
      const latest = await response.json();
      const rows = evidenceRows(latest);
      if (active) setSnapshot({ latest, rows, source });
    }).catch(e => { if (active) setError(e.message); });
    return () => { active = false; };
  }, []);
  if (error) return <div role="alert" className={styles.notice}>Could not load benchmark evidence: {error}. Reload this page to retry.</div>;
  if (!snapshot) return <p role="status">Loading saved benchmark evidence…</p>;
  return <PerformanceView {...snapshot} />;
}

export function PerformanceView({ latest, rows, source }) {
  const [mode, setMode] = useState('standard'), [lang, setLang] = useState('ailang');
  const [scope, setScope] = useState('all'), [search, setSearch] = useState(''), [sort, setSort] = useState('rate');
  const [selected, setSelected] = useState(null);
  // Flagships measured only on the frontier tasks are shown in the frontier panel, never ranked (D3).
  const flagships = useMemo(() => frontierOnlyKeys(latest, mode), [latest, mode]);
  const modeRows = useMemo(() => rows.filter(r => r.mode === mode && !flagships.has(rowKey(r.model, r.harness))), [rows, mode, flagships]);
  const scopes = Array.from(new Set(modeRows.flatMap(r => Object.keys(r.scopes))));
  const current = useMemo(() => currentVersion(modeRows, lang), [modeRows, lang]);
  const visible = useMemo(() => sortRows(modeRows.filter(r =>
    (scopeStats(r, scope, lang) || (lang === 'ailang' && scopeStats(r, scope, 'python'))) &&
    `${r.model} ${r.harness}`.toLowerCase().includes(search.toLowerCase())), { scope, lang, sort, current }),
  [modeRows, scope, lang, search, sort, current]);
  const selectedRow = modeRows.find(r => r.id === selected);
  const primary = useCasesFor(latest, mode).find(u => u.lang === 'ailang' && u.compared.length > 0);
  function download() {
    const url = URL.createObjectURL(new Blob([JSON.stringify(latest, null, 2)], { type: 'application/json' }));
    const a = document.createElement('a'); a.href = url; a.download = 'ailang-benchmark-snapshot.json'; a.click();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  }
  return <div className={styles.page}>
    <div className={styles.topBar}>
      <div className={styles.mode} role="group" aria-label="Evaluation mode">{[['standard', 'Direct model'], ['agent', 'Coding agent']].map(([value, label]) =>
        <button type="button" key={value} aria-pressed={mode === value} onClick={() => { setMode(value); setScope('all'); setSelected(null); }}>{label}</button>)}</div>
      <span className={styles.provenance}>Published {latest.timestamp?.slice(0, 10) || 'date unavailable'} · snapshot {latest.version || 'version unavailable'}
        {source === 'fallback' && <span className={styles.badge}>Static fallback copy</span>}</span>
    </div>
    <section id="which-model" className={styles.section}>
      <HeadlineTiles latest={latest} mode={mode} />
      {flagships.size > 0 && <p className={styles.note}>Fully measured models only. Not ranked: {(panelFor(latest, mode)?.models || []).filter(m => m.frontierOnly).map(pickName).join(', ')}, which ran the frontier tasks only; see <a href="#frontier-tasks">frontier tasks</a>.</p>}
      <CostChart useCase={primary} />
      {latest.recommendations?.useCases?.length > 0 && <><h2 className={styles.h2}>Which model to use</h2>
        <JobsTable latest={latest} /></>}
    </section>
    <section id="compare-models" className={styles.section}>
      <div className={styles.tableTools}><div><h2>Compare models</h2><span>{visible.length} {mode === 'agent' ? 'model + harness configurations' : 'models'} · all saved runs · select a name for its full record</span></div>
        <div className={styles.controls}>
          <label>Language<select value={lang} onChange={e => setLang(e.target.value)}><option value="ailang">AILANG</option><option value="python">Python</option></select></label>
          <label>Tasks<select value={scope} onChange={e => setScope(e.target.value)}>{['all', 'smoke', 'core', 'stretch', 'frontier', 'long-frontier', 'vision', 'experimental', 'unclassified'].filter(s => scopes.includes(s)).map(s => <option key={s} value={s}>{s === 'all' ? 'All measured tasks' : s}</option>)}</select></label>
          <label>Find a model<input type="search" value={search} onChange={e => setSearch(e.target.value)} placeholder="Model or harness…" /></label>
          <label>Order by<select value={sort} onChange={e => setSort(e.target.value)}><option value="rate">Pass rate</option><option value="efficiency">Efficiency score</option><option value="cost">Cost per solved task</option><option value="name">Model name</option></select></label>
        </div></div>
      {modeRows.some(r => r.legacy) && <p className={styles.notice}>Legacy snapshot: scoped cost, timing or provenance may not have been retained. Missing values are shown explicitly.</p>}
      {visible.length ? <ComparisonTable rows={visible} scope={scope} lang={lang} current={current} onSelect={setSelected} selected={selected} />
        : <p role="status" className={styles.notice}>No saved measurements match this mode, language, task group and search. Choose another scope or clear the search.</p>}
      {selectedRow && <EvidenceDetail row={selectedRow} scope={scope} lang={lang} current={current} onClose={() => setSelected(null)} />}
    </section>
    <FrontierPanel panel={panelFor(latest, mode)} />
    <OverallTrends latest={latest} />
    <HowToRead latest={latest} />
    <SavedSnapshots latest={latest} onDownload={download} />
  </div>;
}
