import React from 'react';
import styles from './charts.module.css';

// Figures for the third-party page. Everything is drawn from third_party.json;
// nothing here computes a result the tables do not also show.
// Colours: categorical slots 1 (AILANG) and 2 (the authors' languages), validated
// light and dark (dataviz validate_palette.js, 2026-12-03). The orange is under 3:1
// on white, so every bar carries a visible value label and the tables sit below.

const firstTryGap = (a, p) => Math.round(1000 * (a.firstTry / a.runs - p.firstTry / p.runs)) / 10;

// Bars for one source: the authors' published rows, then ours (first try, which is
// the papers' protocol). A cell with a note is left out, as in the headline.
export function gapBars(s, rows) {
  const theirs = (s.publishedTable?.rows || []).map(r => ({
    key: `t-${r.model}`, group: 'theirs', label: r.model,
    gap: Math.round(10 * (r.firstTry - r.python)) / 10,
    detail: `${s.publishedTable.newLanguage}: ${r.firstTry}% · Python: ${r.python}% (published)`,
  }));
  const ours = rows.filter(r => r.ailang?.runs && r.python?.runs && !r.ailang.note && !r.python.note)
    .map(r => ({
      key: `o-${r.model}`, group: 'ours', label: r.name, paper: !!r.ailang.paperModel,
      gap: firstTryGap(r.ailang, r.python),
      detail: `AILANG: ${Math.round(100 * r.ailang.firstTry / r.ailang.runs)}% · Python: ${Math.round(100 * r.python.firstTry / r.python.runs)}% (first try, measured)`,
    }))
    .sort((a, b) => b.gap - a.gap);
  return { theirs, ours };
}

const ROW = 26, BAR = 16, LABEL_W = 190, PLOT_W = 420, VALUE_W = 56;

export function GapChart({ s, rows }) {
  const { theirs, ours } = gapBars(s, rows);
  if (theirs.length === 0 || ours.length === 0) return null;
  const lang = s.publishedTable.newLanguage;
  const groups = [
    { id: 'theirs', title: `${lang} — published by the authors`, bars: theirs },
    { id: 'ours', title: 'AILANG — measured by us', bars: ours },
  ];
  const x = gap => LABEL_W + PLOT_W * (1 + Math.max(-100, Math.min(0, gap)) / 100); // 0 at the right edge
  let y = 0;
  const laid = groups.map(g => { const top = y + 22; y = top + g.bars.length * ROW + 10; return { ...g, top }; });
  const height = y + 26;
  const width = LABEL_W + PLOT_W + VALUE_W;
  return <figure className={styles.viz}>
    <figcaption className={styles.title}>
      How far each language falls behind Python for the same model — first try, percentage points
    </figcaption>
    <div className={styles.legend} aria-hidden="true">
      <span><i className={styles.swTheirs} />{lang} (authors' models)</span>
      <span><i className={styles.swOurs} />AILANG (our models)</span>
    </div>
    <svg viewBox={`0 0 ${width} ${height}`} className={styles.svg} role="img"
      aria-label={`Gap to Python on the first try. ${groups.map(g => `${g.title}: ${g.bars.map(b => `${b.label} ${b.gap}`).join(', ')}`).join('. ')}.`}>
      {[-100, -75, -50, -25, 0].map(t => <g key={t}>
        <line x1={x(t)} x2={x(t)} y1={14} y2={height - 22} className={t === 0 ? styles.baseline : styles.grid} />
        <text x={x(t)} y={height - 6} className={styles.tick} textAnchor="middle">{t === 0 ? '0 = level with Python' : t}</text>
      </g>)}
      {laid.map(g => <g key={g.id}>
        <text x={0} y={g.top - 8} className={styles.groupLabel}>{g.title}</text>
        {g.bars.map((b, i) => {
          const top = g.top + i * ROW, left = x(b.gap), w = Math.max(2, x(0) - left);
          return <g key={b.key} className={styles.mark}>
            <title>{`${b.label}: ${b.gap > 0 ? '+' : ''}${b.gap} points. ${b.detail}`}</title>
            <rect x={0} y={top} width={width} height={ROW} className={styles.hit} />
            <text x={LABEL_W - 10} y={top + BAR / 2 + 5} textAnchor="end" className={styles.label}>
              {b.label}{b.paper ? ' ◆' : ''}
            </text>
            {/* bar grows left from the zero baseline; the rounded end is the data end */}
            <path className={g.id === 'ours' ? styles.barOurs : styles.barTheirs}
              d={`M${x(0)},${top} H${left + Math.min(4, w)} Q${left},${top} ${left},${top + Math.min(4, w)} V${top + BAR - Math.min(4, w)} Q${left},${top + BAR} ${left + Math.min(4, w)},${top + BAR} H${x(0)} Z`} />
            <text x={x(0) + 6} y={top + BAR / 2 + 5} className={styles.value}>{b.gap > 0 ? '+' : ''}{b.gap}</text>
          </g>;
        })}
      </g>)}
    </svg>
    {ours.some(b => b.paper) && <p className={styles.note}>◆ also one of the paper's own models, so it appears in both groups.</p>}
    {rows.some(r => r.ailang?.note || r.python?.note) && <p className={styles.note}>
      Not shown: {rows.filter(r => r.ailang?.note || r.python?.note).map(r => r.name).join(', ')} — its first-try score measures output format rather than the language; see the note in the table below.</p>}
  </figure>;
}

export function DocSizeChart({ data }) {
  const items = [
    ...data.sources.filter(s => s.documentation).map(s => ({
      key: s.id, label: s.id === 'esolang' ? 'Each esoteric language' : 'PyLang',
      bytes: s.documentation.bytes, what: s.documentation.what, ours: false,
    })),
    { key: 'ailang', label: 'AILANG', bytes: [data.ailangPromptBytes, data.ailangPromptBytes], what: 'the standard AILANG teaching prompt', ours: true },
  ].filter(i => i.bytes?.[1]);
  const max = Math.max(...items.map(i => i.bytes[1]));
  const kb = b => `${Math.round(b / 100) / 10} KB`;
  const width = 640, LW = 170, PW = 380, height = items.length * 34 + 8;
  return <figure className={styles.viz}>
    <figcaption className={styles.title}>Language documentation in each prompt</figcaption>
    <svg viewBox={`0 0 ${width} ${height}`} className={styles.svg} role="img"
      aria-label={items.map(i => `${i.label}: ${i.bytes[0] === i.bytes[1] ? kb(i.bytes[1]) : `${kb(i.bytes[0])} to ${kb(i.bytes[1])}`}`).join('; ')}>
      {items.map((i, n) => {
        const top = 4 + n * 34, w = Math.max(3, PW * i.bytes[1] / max);
        return <g key={i.key} className={styles.mark}>
          <title>{`${i.label}: ${i.what}`}</title>
          <text x={LW - 10} y={top + 13} textAnchor="end" className={styles.label}>{i.label}</text>
          <rect x={LW} y={top} width={w} height={18} rx={4} className={i.ours ? styles.barOurs : styles.barTheirs} />
          <text x={LW + w + 6} y={top + 13} className={styles.value}>
            {i.bytes[0] === i.bytes[1] ? kb(i.bytes[1]) : `${kb(i.bytes[0])}–${kb(i.bytes[1])}`}
          </text>
        </g>;
      })}
    </svg>
  </figure>;
}

// How one problem is run, the same way for every language.
export function MethodDiagram() {
  const box = (x, w, title, sub, cls) => <g>
    <rect x={x} y={20} width={w} height={64} rx={8} className={cls || styles.box} />
    <text x={x + w / 2} y={46} textAnchor="middle" className={styles.boxTitle}>{title}</text>
    <text x={x + w / 2} y={66} textAnchor="middle" className={styles.boxSub}>{sub}</text>
  </g>;
  const arrow = x => <path d={`M${x},52 h22 m-6,-5 l6,5 l-6,5`} className={styles.arrow} />;
  return <figure className={styles.viz}>
    <figcaption className={styles.title}>How every problem is run, in every language</figcaption>
    <svg viewBox="0 0 760 104" className={styles.svg} role="img"
      aria-label="Problem statement plus the language's documentation go to the model; the model writes one program; it runs against the benchmark's own tests, which the model never sees; it passes only if every test passes.">
      {box(0, 150, 'Problem', 'benchmark’s own text')}
      <text x={162} y={14} className={styles.boxSub}>+ language documentation</text>
      {arrow(156)}
      {box(184, 130, 'Model', 'one call')}
      {arrow(320)}
      {box(348, 130, 'Program', 'AILANG or Python')}
      {arrow(484)}
      {box(512, 248, 'All withheld tests pass?', 'pass · or one repair turn, counted apart', styles.boxStrong)}
    </svg>
  </figure>;
}

export function Findings({ data }) {
  const rows = data.results.filter(r => r.source === 'esolang' && r.lang === 'ailang' && r.paperModel);
  const tp = data.trainingProbe?.models || [];
  const runs = data.results.reduce((n, r) => n + r.runs, 0);
  const pub = data.sources.find(s => s.id === 'esolang')?.publishedTable?.rows || [];
  const bestPub = pub.filter(p => rows.some(r => r.paperModel === p.model)).reduce((m, p) => Math.max(m, p.firstTry), 0);
  const pct = r => Math.round(100 * r.firstTry / r.runs);
  return <div className={styles.findings}>
    {rows.length > 0 && <div className={styles.tile}>
      <div className={styles.big}>{Math.min(...rows.map(pct))}% vs {bestPub}%</div>
      <div>EsoLang-Bench, first try, <strong>the paper's own models</strong> ({rows.map(r => r.name).join(', ')}):
        AILANG with its teaching prompt, against the best esoteric language in the paper.</div>
    </div>}
    {tp.length > 0 && <div className={styles.tile}>
      <div className={styles.big}>{tp.filter(m => m.solved === 0).length} of {tp.length}</div>
      <div>models solved <strong>none</strong> of {tp[0].problems} problems in AILANG without its teaching prompt; with it, {tp.filter(m => m.withPrompt === m.problems).length} solved all of them.
        {tp.some(m => m.solved > 0) && <> {tp.filter(m => m.solved > 0).map(m => `${m.name} (${m.solved} solved)`).join(', ')} shows traces of AILANG in its training data.</>}</div>
    </div>}
    <div className={styles.tile}>
      <div className={styles.big}>{runs.toLocaleString('en')}</div>
      <div>graded runs: {new Set(data.results.map(r => r.model)).size} models, AILANG and Python on the same problems, every test withheld from the prompt.</div>
    </div>
  </div>;
}

export function TrainingProbe({ probe }) {
  if (!probe) return null;
  return <section className={styles.probe} id="training-data">
    <h2>Is AILANG in the training data?</h2>
    <p>{probe.method}</p>
    <div className={styles.tableWrap}><table className={styles.table}>
      <thead><tr><th>Model</th><th>Asked "do you know AILANG?"</th><th>No teaching prompt: compiled / solved</th><th>With it (first try)</th></tr></thead>
      <tbody>{probe.models.map(m => <tr key={m.model}>
        <td><strong>{m.name}</strong></td><td>“{m.answer}”</td>
        <td>{m.compiled} / <strong>{m.solved}</strong> of {m.problems}</td>
        <td><strong>{m.withPrompt}</strong> of {m.problems}</td>
      </tr>)}</tbody>
    </table></div>
  </section>;
}

const pctOf = (n, d) => Math.round(1000 * n / d) / 10;
const clean = r => r.ailang?.runs && r.python?.runs && !r.ailang.note && !r.python.note;

// EsoLang-Bench, the paper's own models only: Python and AILANG as we measured them,
// beside the best esoteric language the paper published for the same model. First try.
export function threeWayRows(s, rows) {
  const pub = s.publishedTable?.rows || [];
  return rows.filter(r => clean(r) && r.ailang.paperModel).map(r => {
    const p = pub.find(x => x.model === r.ailang.paperModel);
    if (!p) return null;
    return { key: r.model, name: r.name, paperModel: r.ailang.paperModel, bars: [
      { id: 'python', label: 'Python — measured by us', v: pctOf(r.python.firstTry, r.python.runs) },
      { id: 'theirs', label: `${s.publishedTable.newLanguage} — published`, v: p.firstTry },
      { id: 'ours', label: 'AILANG — measured by us', v: pctOf(r.ailang.firstTry, r.ailang.runs) },
    ] };
  }).filter(Boolean);
}

export function ThreeWayChart({ s, rows }) {
  const groups = threeWayRows(s, rows);
  if (groups.length === 0) return null;
  const LW = 200, PW = 400, ROWH = 22, GAP = 30, width = LW + PW + 60;
  let y = 0;
  const laid = groups.map(g => { const top = y + 22; y = top + g.bars.length * ROWH + GAP - 14; return { ...g, top }; });
  const height = y + 22;
  const x = v => LW + PW * v / 100;
  const cls = id => id === 'ours' ? styles.barOurs : id === 'theirs' ? styles.barTheirs : styles.barPython;
  return <figure className={styles.viz}>
    <figcaption className={styles.title}>Same problems, same model, three languages — first try, % of the 80 problems solved</figcaption>
    <div className={styles.legend} aria-hidden="true">
      <span><i className={styles.swPython} />Python</span>
      <span><i className={styles.swTheirs} />{s.publishedTable.newLanguage} (paper)</span>
      <span><i className={styles.swOurs} />AILANG</span>
    </div>
    <svg viewBox={`0 0 ${width} ${height}`} className={styles.svg} role="img"
      aria-label={groups.map(g => `${g.name}: ${g.bars.map(b => `${b.label} ${b.v}%`).join(', ')}`).join('. ')}>
      {[0, 25, 50, 75, 100].map(t => <g key={t}>
        <line x1={x(t)} x2={x(t)} y1={8} y2={height - 20} className={t === 0 ? styles.baseline : styles.grid} />
        <text x={x(t)} y={height - 4} className={styles.tick} textAnchor="middle">{t}%</text>
      </g>)}
      {laid.map(g => <g key={g.key}>
        <text x={0} y={g.top - 6} className={styles.groupLabel}>{g.name}{g.paperModel !== g.name ? ` (paper: ${g.paperModel})` : ''}</text>
        {g.bars.map((b, i) => {
          const top = g.top + i * ROWH, w = Math.max(2, x(b.v) - LW);
          return <g key={b.id} className={styles.mark}>
            <title>{`${g.name} · ${b.label}: ${b.v}%`}</title>
            <text x={LW - 10} y={top + 12} textAnchor="end" className={styles.label}>{b.label}</text>
            <rect x={LW} y={top} width={w} height={15} rx={3} className={cls(b.id)} />
            <text x={LW + w + 6} y={top + 12} className={styles.value}>{b.v}%</text>
          </g>;
        })}
      </g>)}
    </svg>
    <p className={styles.note}>Our Python and AILANG runs used the default reasoning level; the paper ran GPT-5.4 at "xhigh".</p>
  </figure>;
}

// First try against after one repair turn, AILANG and Python, per model. A repair turn
// shows the model its error once; the papers count only the first try.
export function repairRows(rows) {
  return rows.filter(clean).map(r => ({
    key: r.model, name: r.name,
    arms: [['ailang', 'AILANG'], ['python', 'Python']].map(([id, label]) => ({
      id, label, first: pctOf(r[id].firstTry, r[id].runs), after: pctOf(r[id].passes, r[id].runs),
    })),
  }));
}

export function RepairChart({ rows, total }) {
  const groups = repairRows(rows);
  if (groups.length === 0) return null;
  const LW = 200, PW = 380, ROWH = 22, width = LW + PW + 110;
  const lo = Math.max(0, Math.floor(Math.min(...groups.flatMap(g => g.arms.map(a => a.first))) / 10) * 10 - 10);
  const x = v => LW + PW * (v - lo) / (100 - lo);
  let y = 0;
  const laid = groups.map(g => { const top = y + 22; y = top + g.arms.length * ROWH + 10; return { ...g, top }; });
  const height = y + 22;
  const ticks = []; for (let t = lo; t <= 100; t += lo >= 50 ? 10 : 25) ticks.push(t);
  return <figure className={styles.viz}>
    <figcaption className={styles.title}>What one repair turn buys — first try (hollow) to after seeing the error once (solid), % of {total ? `${total} problems` : 'problems'} solved</figcaption>
    <div className={styles.legend} aria-hidden="true">
      <span><i className={styles.swOurs} />AILANG</span>
      <span><i className={styles.swPython} />Python</span>
    </div>
    <svg viewBox={`0 0 ${width} ${height}`} className={styles.svg} role="img"
      aria-label={groups.map(g => `${g.name}: ${g.arms.map(a => `${a.label} ${a.first}% first try, ${a.after}% after repair`).join('; ')}`).join('. ')}>
      {ticks.map(t => <g key={t}>
        <line x1={x(t)} x2={x(t)} y1={8} y2={height - 20} className={styles.grid} />
        <text x={x(t)} y={height - 4} className={styles.tick} textAnchor="middle">{t}%</text>
      </g>)}
      {laid.map(g => <g key={g.key}>
        <text x={0} y={g.top - 6} className={styles.groupLabel}>{g.name}</text>
        {g.arms.map((a, i) => {
          const cy = g.top + i * ROWH + 8, c = a.id === 'ailang' ? styles.dotOurs : styles.dotPython;
          return <g key={a.id} className={styles.mark}>
            <title>{`${g.name} · ${a.label}: ${a.first}% first try → ${a.after}% after one repair`}</title>
            <text x={LW - 10} y={cy + 4} textAnchor="end" className={styles.label}>{a.label}</text>
            <line x1={x(a.first)} x2={x(a.after)} y1={cy} y2={cy} className={c} strokeWidth={3} />
            <circle cx={x(a.first)} cy={cy} r={5} className={`${c} ${styles.hollow}`} />
            <circle cx={x(a.after)} cy={cy} r={5} className={c} />
            <text x={LW + PW + 12} y={cy + 4} className={styles.value}>{a.first}% → {a.after}%</text>
          </g>;
        })}
      </g>)}
    </svg>
    {rows.some(r => r.ailang?.note || r.python?.note) && <p className={styles.note}>
      Not shown: {rows.filter(r => r.ailang?.note || r.python?.note).map(r => r.name).join(', ')} — see the note in the table below.</p>}
  </figure>;
}
