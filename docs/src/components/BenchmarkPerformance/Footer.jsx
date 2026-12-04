import React from 'react';
import { MIN_CURRENT_RUNS } from '../../lib/benchmarkEvidence.mjs';
import styles from './styles.module.css';

// Every caveat the page used to spread over eight notes, in one place, plus the
// saved snapshots and the download.

export function HowToRead({ latest }) {
  const rec = latest.recommendations;
  return <section id="how-to-read" className={styles.howTo}>
    <h2>How to read these numbers</h2>
    <ul>
      <li><strong>Direct model or coding agent.</strong> Direct model: one API call, plus one repair turn when the program fails. Coding agent: the model inside a named harness (Claude Code, Codex, agy) working over many turns. The two are never ranked together.</li>
      <li><strong>Who is compared.</strong> Only models with at least {MIN_CURRENT_RUNS} runs on the current release are ranked together. Models with fewer runs, or measured only on older releases, are listed apart. Runs that failed for harness reasons are not measurements and are not counted. Flagships run only the frontier tasks, so they are not ranked; they appear in the frontier panel.</li>
      <li><strong>Headline and chart against table.</strong> The top of the page uses only current-release runs. The table pools every saved run for a model, which can span releases; such rows say so. That is why a model's rate can differ slightly between the two.</li>
      {rec?.rules && <li><strong>Picks.</strong> {rec.rules}</li>}
      <li><strong>Cost per solved task</strong> includes the cost of failed attempts. API prices, list-price equivalents for subscription runs and free local runs are kept apart; a model whose runs mix them shows —.</li>
      <li><strong>— means not measured or not retained.</strong> A measured zero is shown as zero.</li>
      <li><strong>Trends.</strong> A snapshot can reuse runs from earlier releases, and the models and tasks change over time. Only a fixed panel isolates language progress; see the <a href="/docs/benchmarks/elo">ELO page</a>.</li>
    </ul>
    {Array.isArray(rec?.tiers) && rec.tiers.length > 0 && <details className={styles.definitions}>
      <summary>What the task tiers stand for</summary>
      <div className={styles.tableWrap}><table className={styles.table}>
        <thead><tr><th>Tier</th><th>Real work it stands for</th><th>Examples from the suite</th></tr></thead>
        <tbody>{rec.tiers.map(t => <tr key={t.tier}><td>{t.tier}</td><td>{t.realWork}</td><td>{t.examples}</td></tr>)}</tbody>
      </table></div>
    </details>}
    <details className={styles.definitions}><summary>Changes to the benchmark suite ({latest.events?.length || 0})</summary>
      {latest.events?.length ? <ul>{latest.events.map((e, i) => <li key={i}><strong>{e.version}</strong> — {e.label}{e.affects_tiers?.length ? ` (${e.affects_tiers.join(', ')})` : ''}</li>)}</ul>
        : <p>No suite changes retained in this snapshot.</p>}</details>
  </section>;
}

export function SavedSnapshots({ latest, onDownload }) {
  const n = latest.history?.length || 0;
  return <section id="saved-history" className={styles.footer}>
    <p>{n} saved snapshots · <button className={styles.linkButton} type="button" onClick={onDownload}>download this one</button> · more:{' '}
      <a href="/docs/benchmarks/explorer">agent harnesses</a>, <a href="/docs/benchmarks/os-model-leaderboard">local models</a>,{' '}
      <a href="/docs/benchmarks/gallery">task specs</a>, <a href="/docs/benchmarks/value">cost and value</a>, <a href="/docs/benchmarks/elo">ELO</a></p>
    <details><summary>Browse the {n} saved snapshots</summary>
      <div className={styles.tableWrap}><table className={styles.table}><thead><tr><th>Snapshot</th><th>Published</th><th>Saved runs</th><th>Model ELO retained</th></tr></thead>
        <tbody>{(latest.history || []).map((h, i) => <tr key={`${h.version}/${i}`}><td>{h.version}</td><td>{h.timestamp?.slice(0, 10) || 'Not retained'}</td><td>{h.totalRuns ?? 'Not retained'}</td><td>{Object.keys(h.ratings?.models || {}).length || 'Not retained'}</td></tr>)}</tbody></table></div>
    </details>
  </section>;
}
