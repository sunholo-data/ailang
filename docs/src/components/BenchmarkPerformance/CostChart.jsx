import React from 'react';
import { MIN_CURRENT_RUNS } from '../../lib/benchmarkEvidence.mjs';
import { pickName, rate, usd } from './Headline';
import styles from './styles.module.css';

// Pass rate against cost per solved task, one dot per model compared on the
// current release (the recommendations block). Higher is stronger, further left
// is cheaper. One series, so no legend: the title names it and every dot carries
// its name. Colour: categorical slot 1 (validated with the third-party page).

const W = 720, H = 300, L = 52, R = 24, T = 18, B = 42;
const CHAR = 6.6, BOLD = 7.3; // px per character of a 12px label (regular, bold), for collision checks

export function costChartLayout(compared, strongest, value) {
  const pts = compared.filter(p => Number.isFinite(p.costPerSuccessUsd) && p.costPerSuccessUsd > 0);
  if (pts.length < 2) return null;
  const costs = pts.map(p => p.costPerSuccessUsd), rates = pts.map(p => p.passRate);
  const lo = Math.floor(Math.log10(Math.min(...costs))), hi = Math.ceil(Math.log10(Math.max(...costs)));
  const yMin = Math.max(0, Math.min(0.5, Math.floor((Math.min(...rates) - 0.05) * 10) / 10));
  const x = c => L + (W - L - R) * (Math.log10(c) - lo) / Math.max(1, hi - lo);
  const y = r => T + (H - T - B) * (1 - (r - yMin) / (1 - yMin));
  const isPick = p => [strongest, value].some(s => s && s.model === p.model && s.harness === p.harness);
  // Place picks first so they get the best label spot, then the rest by pass rate.
  const order = [...pts].sort((a, b) => (isPick(b) - isPick(a)) || (b.passRate - a.passRate));
  const dots = pts.map(p => ({ p, cx: x(p.costPerSuccessUsd), cy: y(p.passRate) }));
  const boxes = dots.map(d => ({ x: d.cx - 8, y: d.cy - 8, w: 16, h: 16 }));
  const placed = order.map(p => {
    const cx = x(p.costPerSuccessUsd), cy = y(p.passRate), text = pickName(p), w = text.length * (isPick(p) ? BOLD : CHAR) + 6, h = 15;
    // Candidate spots around the dot, in order of preference: eight close to it, then
    // eight farther out that get a leader line. The one that overlaps the fewest
    // labels and dots wins; inside the plot always beats outside.
    const near = [['start', 11, 4], ['end', -11, 4], ['start', 5, -12], ['start', 5, 21],
      ['end', -5, -12], ['end', -5, 21], ['middle', 0, -14], ['middle', 0, 24]];
    const far = [['start', 14, -30], ['end', -14, -30], ['start', 14, 40], ['end', -14, 40],
      ['middle', 0, -34], ['middle', 0, 44], ['start', 30, 4], ['end', -30, 4]];
    const spots = [...near, ...far].map(([anchor, dx, dy], i) => {
      const tx = cx + dx, ty = cy + dy;
      return { anchor, tx, ty, w, h, lead: i >= near.length, beside: i < 2, x: anchor === 'start' ? tx : anchor === 'end' ? tx - w : tx - w / 2, y: ty - 11 };
    });
    const inside = s => s.x >= L + 2 && s.x + s.w <= W && s.y >= 0 && s.y + s.h <= H - B + 6;
    const area = (a, b) => Math.max(0, Math.min(a.x + a.w, b.x + b.w) - Math.max(a.x, b.x)) * Math.max(0, Math.min(a.y + a.h, b.y + b.h) - Math.max(a.y, b.y));
    // A label above, below or away from its dot that sits nearer another dot reads
    // as that dot's label: penalise it. A label on its dot's own line is never ambiguous.
    const gap = (s, px, py) => Math.hypot(Math.max(s.x - px, 0, px - s.x - s.w), Math.max(s.y - py, 0, py - s.y - s.h));
    const ambiguous = s => !s.beside && dots.some(d => d.p !== p && gap(s, d.cx, d.cy) < gap(s, cx, cy)) ? 400 : 0;
    const cost = (s, i) => (inside(s) ? 0 : 1e6) + boxes.reduce((n, b) => n + area(s, b), 0) + ambiguous(s) + i * 0.5;
    const spot = spots.reduce((best, s, i) => cost(s, i) < best.c ? { s, c: cost(s, i) } : best, { s: spots[0], c: Infinity }).s;
    boxes.push(spot);
    return { p, cx, cy, text, pick: isPick(p), label: spot };
  });
  const xTicks = []; for (let e = lo; e <= hi; e++) xTicks.push({ v: 10 ** e, at: x(10 ** e) });
  const yTicks = []; for (let r = yMin; r <= 1.0001; r += 0.1) yTicks.push({ v: r, at: y(r) });
  return { placed, xTicks, yTicks, width: W, height: H };
}

const BASIS = { metered: 'API price', 'list-price-equivalent': 'list price; run on a subscription' };

export default function CostChart({ useCase }) {
  if (!useCase) return null;
  const layout = costChartLayout(useCase.compared, useCase.strongest, useCase.value);
  if (!layout) return null;
  const bases = Array.from(new Set(useCase.compared.map(p => BASIS[p.costBasis] || p.costBasis)));
  const { placed, xTicks, yTicks, width, height } = layout;
  return <figure className={styles.viz}>
    <figcaption className={styles.vizTitle}>{useCase.title}: pass rate against cost per solved task</figcaption>
    <p className={styles.vizSub}>Higher is stronger · further left is cheaper (log scale) · {useCase.version}</p>
    <svg viewBox={`0 0 ${width} ${height}`} className={styles.svg} role="img"
      aria-label={`${useCase.title}. ${placed.map(d => `${d.text}: ${rate(d.p)} passed, ${usd(d.p.costPerSuccessUsd)} per solved task`).join('; ')}.`}>
      {yTicks.map(t => <g key={`y${t.v.toFixed(1)}`}>
        <line x1={L} x2={width - R} y1={t.at} y2={t.at} className={styles.gridLine} />
        <text x={L - 8} y={t.at + 4} textAnchor="end" className={styles.tick}>{Math.round(t.v * 100)}%</text>
      </g>)}
      {xTicks.map(t => <g key={`x${t.v}`}>
        <line x1={t.at} x2={t.at} y1={T} y2={height - B} className={styles.gridLine} />
        <text x={t.at} y={height - B + 18} textAnchor="middle" className={styles.tick}>{usd(t.v)}</text>
      </g>)}
      <text x={(L + width - R) / 2} y={height - 4} textAnchor="middle" className={styles.tick}>cost per solved task</text>
      {placed.map(d => <g key={`${d.p.model}/${d.p.harness}`} className={styles.mark}>
        <title>{`${d.text}: ${d.p.passes} of ${d.p.runs} passed (${rate(d.p)}), ${usd(d.p.costPerSuccessUsd)} per solved task`}</title>
        <circle cx={d.cx} cy={d.cy} r={14} className={styles.hit} />
        {d.label.lead && <line x1={d.cx} y1={d.cy} x2={d.label.anchor === 'start' ? d.label.x - 2 : d.label.anchor === 'end' ? d.label.x + d.label.w + 2 : d.label.tx}
          y2={d.label.ty < d.cy ? d.label.ty + 3 : d.label.ty - 12} className={styles.leader} />}
        <circle cx={d.cx} cy={d.cy} r={d.pick ? 7 : 5.5} className={styles.dot} />
        <text x={d.label.tx} y={d.label.ty} textAnchor={d.label.anchor} className={d.pick ? styles.dotLabelStrong : styles.dotLabel}>{d.text}</text>
      </g>)}
    </svg>
    <p className={styles.vizNote}>{placed.length} models with at least {MIN_CURRENT_RUNS} runs on {useCase.version}. Cost: {bases.join(', ')}. Hover a dot for its counts.</p>
  </figure>;
}
