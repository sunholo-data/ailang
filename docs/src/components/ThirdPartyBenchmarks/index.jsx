import React, { useEffect, useState } from 'react';
import { benchmarkFetch } from '../../lib/benchmarkFetch';
import styles from './styles.module.css';
import { DocSizeChart, Findings, GapChart, MethodDiagram, RepairChart, ThreeWayChart, TrainingProbe } from './Charts';

// Renders benchmarks/third_party.json, written by tools/thirdparty-bench/summarize.py.
// Nothing here computes a result: it lays out the saved pass counts side by side.

const TIERS = ['easy', 'medium', 'hard', 'extra_hard'];
const pct = (n, d) => d ? `${Math.round((100 * n) / d)}%` : '—';

// One row per model: AILANG and Python cells for a source.
export function modelRows(results, source) {
  const by = {};
  results.filter(r => r.source === source).forEach(r => {
    const row = by[r.model] || (by[r.model] = { model: r.model, name: r.name, family: r.family });
    row[r.lang] = r;
  });
  return Object.values(by).sort((a, b) => a.family.localeCompare(b.family));
}

function Cell({ c }) {
  if (!c || !c.runs) return <td>Not run yet</td>;
  return <td>
    <strong>{pct(c.passes, c.runs)}</strong> <small>{c.passes}/{c.runs}</small>
    <small>first try {pct(c.firstTry, c.runs)}{c.note && ' *'}</small>
    {c.note && <small className={styles.note}>* {c.note}</small>}
  </td>;
}

function Gap({ a, p }) {
  if (!a || !p || !a.runs || !p.runs) return <td>—</td>;
  const g = Math.round(100 * (a.passes / a.runs - p.passes / p.runs));
  const f = Math.round(100 * (a.firstTry / a.runs - p.firstTry / p.runs));
  return <td><strong>{g > 0 ? `+${g}` : g}</strong> <small>first try {f > 0 ? `+${f}` : f}</small></td>;
}

const signed = n => (n > 0 ? `+${n}` : `${n}`);
const span = xs => xs.length === 0 ? null : Math.min(...xs) === Math.max(...xs) ? signed(Math.min(...xs)) : `${signed(Math.min(...xs))} to ${signed(Math.max(...xs))}`;

// First-try gap to Python, in points: the published languages vs AILANG. First try is
// the protocol both papers used, so it is the like-for-like column.
export function headlineGaps(s, rows) {
  const theirs = (s.publishedTable?.rows || []).map(r => Math.round(r.firstTry - r.python));
  const measured = rows.filter(r => r.ailang?.runs && r.python?.runs);
  // A cell with a note measured something other than the language (see summarize.py NOTES).
  const clean = measured.filter(r => !r.ailang.note && !r.python.note);
  const ours = clean.map(r => Math.round(100 * (r.ailang.firstTry / r.ailang.runs - r.python.firstTry / r.python.runs)));
  return { theirs: span(theirs), ours: span(ours), n: ours.length, left: measured.filter(r => !clean.includes(r)).map(r => r.name) };
}

function Published({ t }) {
  if (!t) return null;
  const feedback = t.rows.some(r => r.withFeedback != null);
  return <>
    <h3>Published by the authors</h3>
    <div className={styles.tableWrap}><table className={styles.table}>
      <thead><tr><th>Their model</th><th>{t.newLanguage}, first try</th>{feedback && <th>With interpreter feedback</th>}<th>Python</th><th>Gap, first try (points)</th></tr></thead>
      <tbody>{t.rows.map(r => <tr key={r.model}>
        <td><strong>{r.model}</strong>{r.note && <small>{r.note}</small>}</td>
        <td>{r.firstTry}%</td>{feedback && <td>{r.withFeedback != null ? `${r.withFeedback}%` : '—'}</td>}
        <td>{r.python}%</td><td><strong>{signed(Math.round(r.firstTry - r.python))}</strong></td>
      </tr>)}</tbody>
    </table></div>
    <p className={styles.source}>{t.caption}</p>
  </>;
}

function SourceSection({ s, results, standalone }) {
  const rows = modelRows(results, s.id);
  const g = headlineGaps(s, rows);
  const problems = rows[0]?.ailang?.runs && rows[0].ailang.trials ? rows[0].ailang.runs / rows[0].ailang.trials : null;
  return <section className={styles.section} id={standalone ? 'results' : s.id}>
    <h2>{standalone ? 'Results' : s.name}</h2>
    {!standalone && <p>{s.what}</p>}
    <p className={styles.published}><strong>What the authors measured:</strong> {s.published}</p>
    {g.theirs && g.ours && <p className={styles.headline}>Gap to Python on the first try: <strong>{s.publishedTable.newLanguage} {g.theirs} points</strong> for the authors' models; <strong>AILANG {g.ours} points</strong> for ours ({g.n} model{g.n === 1 ? '' : 's'}{g.left.length > 0 && `; ${g.left.join(', ')} left out, see the note in the table`}).</p>}
    {standalone && s.id === 'esolang' && <ThreeWayChart s={s} rows={rows} />}
    <GapChart s={s} rows={rows} />
    {standalone && <RepairChart rows={rows} total={problems} />}
    <Published t={s.publishedTable} />
    <h3>AILANG, measured by us</h3>
    <div className={styles.tableWrap}><table className={styles.table}>
      <thead><tr><th>Model</th><th>AILANG</th><th>Python</th><th>AILANG − Python (points)</th><th>Runs</th></tr></thead>
      <tbody>{rows.map(r => <tr key={r.model}>
        <td><strong>{r.name}</strong><small>{r.family}</small>{(r.ailang || r.python).paperModel && <small className={styles.paper}>Also in the paper, as {(r.ailang || r.python).paperModel}</small>}</td>
        <Cell c={r.ailang} /><Cell c={r.python} /><Gap a={r.ailang} p={r.python} />
        <td><small>{(r.ailang || r.python).trials} trial{(r.ailang || r.python).trials > 1 ? 's' : ''}</small></td>
      </tr>)}</tbody>
    </table></div>
    {s.id === 'esolang' && rows.length > 0 && <details className={styles.details}>
      <summary>AILANG pass rate by difficulty tier</summary>
      <div className={styles.tableWrap}><table className={styles.table}>
        <thead><tr><th>Model</th>{TIERS.map(t => <th key={t}>{t.replace('_', ' ')}</th>)}</tr></thead>
        <tbody>{rows.filter(r => r.ailang).map(r => <tr key={r.model}><td>{r.name}</td>
          {TIERS.map(t => { const c = (r.ailang.byTier || {})[t]; return <td key={t}>{c ? `${pct(c.passes, c.runs)} (${c.passes}/${c.runs})` : '—'}</td>; })}</tr>)}</tbody>
      </table></div>
    </details>}
    <p className={styles.source}>Source: <a href={s.paper}>paper</a> · <a href={s.repo}>repository</a> (commit <code>{s.commit.slice(0, 7)}</code>) · {s.licence}</p>
  </section>;
}

// source: one benchmark's page (its results, the method, and for EsoLang-Bench the
// training-data probe, which used its problems). view="summary": the headline tiles only.
export function ThirdPartyView({ data, source, view }) {
  const meta = <p className={styles.meta}>Updated {data.generated} · AILANG {data.ailangVersions.join(', ') || 'version not recorded'} · {data.mode}</p>;
  if (view === 'summary') return <div className={styles.page}>{meta}<Findings data={data} /></div>;
  if (source) {
    const s = data.sources.find(x => x.id === source);
    if (!s) return <div role="alert">No results for “{source}” in third_party.json.</div>;
    return <div className={styles.page}>
      {meta}
      <SourceSection s={s} results={data.results} standalone />
      <MethodDiagram />
      {data.ailangPromptBytes && <DocSizeChart data={data} />}
      {source === 'esolang' && <TrainingProbe probe={data.trainingProbe} />}
    </div>;
  }
  return <div className={styles.page}>
    <p className={styles.meta}>Updated {data.generated} · AILANG {data.ailangVersions.join(', ') || 'version not recorded'} · {data.mode}</p>
    <Findings data={data} />
    <MethodDiagram />
    {data.ailangPromptBytes && <DocSizeChart data={data} />}
    {data.sources.map(s => <SourceSection key={s.id} s={s} results={data.results} />)}
    <TrainingProbe probe={data.trainingProbe} />
  </div>;
}

export default function ThirdPartyBenchmarks({ source, view }) {
  const [data, setData] = useState(null), [error, setError] = useState(null);
  useEffect(() => {
    let live = true;
    benchmarkFetch('third_party.json')
      .then(r => { if (!r.ok) throw new Error(`request failed (${r.status})`); return r.json(); })
      .then(d => { if (live) setData(d); })
      .catch(e => { if (live) setError(e.message); });
    return () => { live = false; };
  }, []);
  if (error) return <div role="alert">Could not load the third-party results: {error}. Reload to retry.</div>;
  if (!data) return <p role="status">Loading third-party results…</p>;
  return <ThirdPartyView data={data} source={source} view={view} />;
}
