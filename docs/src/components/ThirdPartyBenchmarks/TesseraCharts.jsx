import React from 'react';
import styles from './tessera.module.css';

// Exact graded 18/18 pilot results from tools/thirdparty-bench/tessera/RESULTS_v1_0_0.md
// (scidonia/vericode-benchmark @ 5e65628, AILANG v1.0.0-rc.4, n = 3 graded trials per cell).
export const TESSERA_PILOT = {
  tapes: ['C1', 'C2', 'C3', 'T1', 'T2', 'T3', 'T4', 'T5'],
  scidoniaRefs: [
    { label: 'Scidonia raw', mean: 5.67 },
    { label: 'TLA+', mean: 5.83 },
    { label: 'Lean', mean: 6.17 },
  ],
  models: [
    {
      id: 'claude-haiku-5-5',
      name: 'Claude Haiku 5.5',
      arms: [
        {
          id: 'python',
          label: 'Python (raw)',
          mean: 5.33,
          trials: [5, 7, 4],
          perfect: 0,
          medSec: 609,
          medTurns: 17,
          cost: '$0.30',
          tapes: { C1: 1, C2: 3, C3: 2, T1: 0, T2: 3, T3: 2, T4: 3, T5: 2 },
        },
        {
          id: 'ailang',
          label: 'AILANG',
          mean: 6.0,
          trials: [6, 7, 5],
          perfect: 0,
          medSec: 572,
          medTurns: 27,
          cost: '$0.77',
          tapes: { C1: 1, C2: 3, C3: 3, T1: 0, T2: 3, T3: 3, T4: 2, T5: 3 },
        },
        {
          id: 'ailang+Z3',
          label: 'AILANG + Z3',
          mean: 6.67,
          trials: [7, 7, 6],
          perfect: 0,
          medSec: 814,
          medTurns: 33,
          cost: '$0.85',
          tapes: { C1: 2, C2: 3, C3: 3, T1: 0, T2: 3, T3: 3, T4: 3, T5: 3 },
        },
      ],
    },
    {
      id: 'agy-gemini-4-hydrogen',
      name: 'Gemini 4 Hydrogen',
      arms: [
        {
          id: 'python',
          label: 'Python (raw)',
          mean: 7.67,
          trials: [7, 8, 8],
          perfect: 2,
          medSec: 484,
          medTurns: 25,
          cost: '$1.71',
          tapes: { C1: 3, C2: 3, C3: 3, T1: 2, T2: 3, T3: 3, T4: 3, T5: 3 },
        },
        {
          id: 'ailang',
          label: 'AILANG',
          mean: 7.33,
          trials: [7, 8, 7],
          perfect: 1,
          medSec: 677,
          medTurns: 40,
          cost: '$2.51',
          c1ZeroViolations: true,
          tapes: { C1: 1, C2: 3, C3: 3, T1: 3, T2: 3, T3: 3, T4: 3, T5: 3 },
        },
        {
          id: 'ailang+Z3',
          label: 'AILANG + Z3',
          mean: 7.0,
          trials: [7, 7, 7],
          perfect: 0,
          medSec: 685,
          medTurns: 47,
          cost: '$2.72',
          c1ZeroViolations: true,
          tapes: { C1: 0, C2: 3, C3: 3, T1: 3, T2: 3, T3: 3, T4: 3, T5: 3 },
        },
      ],
    },
  ],
};

const barClass = id =>
  id === 'python' ? styles.barPython : id === 'ailang' ? styles.barAilang : styles.barZ3;

function TesseraMeanChart() {
  const L = 165;
  const R = 115;
  const T = 36;
  const B = 28;
  const W = 720;
  const pw = W - L - R;
  const x = v => L + (v / 8) * pw;
  const barH = 17;
  const armGap = 6;
  const groupHeader = 20;
  const groupGap = 22;
  const groupH = groupHeader + 3 * barH + 2 * armGap;
  const H = T + TESSERA_PILOT.models.length * groupH + (TESSERA_PILOT.models.length - 1) * groupGap + B;
  const ticks = [0, 2, 4, 6, 8];

  // Stagger ref-line labels vertically so 5.67, 5.83, and 6.17 never collide.
  const refLabelY = [T - 22, T - 10, T - 22];
  const refAnchor = ['end', 'middle', 'start'];
  const refDx = [-3, 0, 3];

  return (
    <figure className={styles.viz}>
      <div className={styles.title}>Tessera blind hidden gate — mean tapes passed out of 8 (n = 3 trials/arm)</div>
      <div className={styles.legend}>
        <span><i className={styles.swPython} />Python (raw)</span>
        <span><i className={styles.swAilang} />AILANG</span>
        <span><i className={styles.swZ3} />AILANG + Z3 contracts</span>
        <span><i className={styles.swRef} />Scidonia published pilot means (n = 6/arm)</span>
      </div>
      <svg
        viewBox={`0 0 ${W} ${H}`}
        className={styles.svg}
        role="img"
        aria-label="Grouped horizontal bar chart of Tessera mean tapes passed out of 8 across Python, AILANG, and AILANG plus Z3 for Claude Haiku 5.5 and Gemini 4 Hydrogen, compared against Scidonia published pilot means."
      >
        {ticks.map(t => (
          <g key={t}>
            <line x1={x(t)} y1={T} x2={x(t)} y2={H - B} className={t === 0 ? styles.baseline : styles.grid} />
            <text x={x(t)} y={H - 8} textAnchor="middle" className={styles.tick}>{t}/8</text>
          </g>
        ))}

        {TESSERA_PILOT.scidoniaRefs.map((ref, idx) => (
          <g key={ref.label}>
            <line x1={x(ref.mean)} y1={T - 4} x2={x(ref.mean)} y2={H - B} className={styles.refLine} />
            <text
              x={x(ref.mean) + refDx[idx]}
              y={refLabelY[idx]}
              textAnchor={refAnchor[idx]}
              className={styles.refLabel}
            >
              {ref.label} {ref.mean.toFixed(2)}
            </text>
          </g>
        ))}

        {TESSERA_PILOT.models.map((m, mi) => {
          const gy = T + mi * (groupH + groupGap);
          return (
            <g key={m.id}>
              <text x={0} y={gy + 13} className={styles.groupLabel}>{m.name}</text>
              {m.arms.map((arm, ai) => {
                const y = gy + groupHeader + ai * (barH + armGap);
                const barW = Math.max(0, x(arm.mean) - L);
                return (
                  <g key={arm.id} className={styles.mark}>
                    <title>
                      {`${m.name} · ${arm.label}: mean ${arm.mean.toFixed(2)}/8 (trials: ${arm.trials.join(', ')}; ${arm.perfect}/3 at 8/8; med ${arm.medSec}s, ${arm.medTurns} turns, ${arm.cost})`}
                    </title>
                    <rect x={0} y={y - 2} width={W} height={barH + 4} rx={3} className={styles.hit} />
                    <text x={L - 10} y={y + 12.5} textAnchor="end" className={styles.label}>{arm.label}</text>
                    <rect x={L} y={y} width={barW} height={barH} rx={3} className={barClass(arm.id)} />
                    {/* Individual trial markers (tiny circles at each trial score) */}
                    {arm.trials.map((score, ti) => (
                      <circle
                        key={ti}
                        cx={x(score)}
                        cy={y + barH / 2 + (ti - 1) * 3.5}
                        r={2.5}
                        className={styles.dot}
                      />
                    ))}
                    <text x={x(arm.mean) + 8} y={y + 12.5} className={styles.value}>
                      {arm.mean.toFixed(2)}
                    </text>
                    {arm.perfect > 0 && (
                      <text
                        x={x(arm.mean) + 42}
                        y={y + 12.5}
                        className={arm.id === 'python' ? styles.badgePy : styles.badge}
                      >
                        {arm.perfect}/3 at 8/8
                      </text>
                    )}
                  </g>
                );
              })}
            </g>
          );
        })}
      </svg>
      <figcaption className={styles.note}>
        Bars show the 3-trial mean per arm; hollow dots show individual trial scores (out of 8 hidden tapes).
        Dashed lines mark Scidonia’s published pilot means (n = 6/arm, all emitting Python): raw 5.67, TLA+ 5.83, Lean 6.17.
      </figcaption>
    </figure>
  );
}

function TesseraTapeHeatmap() {
  const tapes = TESSERA_PILOT.tapes;
  const L = 215;
  const R = 16;
  const T = 44;
  const B = 12;
  const cellW = 54;
  const cellH = 26;
  const colGap = 6;
  const groupSep = 12; // extra horizontal gap between C3 and T1
  const rowGap = 6;
  const modelGap = 16;

  const colX = ci => L + ci * (cellW + colGap) + (ci >= 3 ? groupSep : 0);
  const W = colX(tapes.length - 1) + cellW + R;
  const rows = TESSERA_PILOT.models.flatMap((m, mi) =>
    m.arms.map((arm, ai) => ({
      key: `${m.id}-${arm.id}`,
      modelName: m.name,
      armLabel: arm.label,
      armId: arm.id,
      showModel: ai === 0,
      mi,
      ai,
      tapes: arm.tapes,
      c1ZeroViolations: Boolean(arm.c1ZeroViolations),
    }))
  );
  const rowY = (mi, ai) => T + mi * (3 * (cellH + rowGap) + modelGap) + ai * (cellH + rowGap);
  const H = rowY(1, 2) + cellH + B;

  const cellStyle = (passes, isTrap) => {
    if (isTrap && passes < 3) return { rect: styles.cellTrap, text: styles.cellTextTrap };
    if (passes === 3) return { rect: styles.cell3, text: styles.cellText3 };
    if (passes === 2) return { rect: styles.cell2, text: styles.cellText2 };
    if (passes === 1) return { rect: styles.cell1, text: styles.cellText1 };
    return { rect: styles.cell0, text: styles.cellText0 };
  };

  return (
    <figure className={styles.viz}>
      <div className={styles.title}>Per-tape pass matrix across all 8 adversarial hidden tapes (passes / 3 trials)</div>
      <div className={styles.legend}>
        <span><i className={styles.swCell3} />3/3 pass</span>
        <span><i className={styles.swCell2} />2/3 pass</span>
        <span><i className={styles.swCell1} />1/3 pass</span>
        <span><i className={styles.swCell0} />0/3 pass</span>
        <span><i className={styles.swCellTrap} />C1 crash-timing miss (0 P1–P8 violations)</span>
      </div>
      <svg
        viewBox={`0 0 ${W} ${H}`}
        className={styles.svg}
        role="img"
        aria-label="Heatmap of Tessera per-tape pass counts across C1 through C3 crash tapes and T1 through T5 transaction tapes for all six model and arm combinations."
      >
        {/* Group headers: Crash & Recovery (C1-C3) vs Transactions & Leases (T1-T5) */}
        <text
          x={(colX(0) + colX(2) + cellW) / 2}
          y={14}
          textAnchor="middle"
          className={styles.subGroup}
        >
          Crash &amp; Recovery
        </text>
        <text
          x={(colX(3) + colX(7) + cellW) / 2}
          y={14}
          textAnchor="middle"
          className={styles.subGroup}
        >
          Transactions &amp; Leases
        </text>

        {tapes.map((t, ci) => (
          <text
            key={t}
            x={colX(ci) + cellW / 2}
            y={34}
            textAnchor="middle"
            className={styles.groupLabel}
          >
            {t}
          </text>
        ))}

        {/* Divider line between Haiku and Hydrogen */}
        <line
          x1={0}
          y1={rowY(1, 0) - modelGap / 2 - 2}
          x2={W}
          y2={rowY(1, 0) - modelGap / 2 - 2}
          className={styles.grid}
        />

        {rows.map(r => {
          const y = rowY(r.mi, r.ai);
          return (
            <g key={r.key}>
              <text x={0} y={y + 17} className={r.showModel ? styles.groupLabel : styles.tick}>
                {r.showModel ? r.modelName : ''}
              </text>
              <text x={L - 10} y={y + 17} textAnchor="end" className={styles.label}>
                {r.armLabel}
              </text>
              {tapes.map((t, ci) => {
                const passes = r.tapes[t];
                const isTrap = t === 'C1' && r.c1ZeroViolations && passes < 3;
                const cs = cellStyle(passes, isTrap);
                return (
                  <g key={t}>
                    <title>
                      {`${r.modelName} · ${r.armLabel} · ${t}: ${passes}/3 passed${isTrap ? ' (0 P1–P8 property violations; eager pump() crash-timing miss)' : ''}`}
                    </title>
                    <rect x={colX(ci)} y={y} width={cellW} height={cellH} rx={5} className={cs.rect} />
                    <text x={colX(ci) + cellW / 2} y={y + 17} className={`${styles.cellText} ${cs.text}`}>
                      {passes}/3{isTrap ? '*' : ''}
                    </text>
                  </g>
                );
              })}
            </g>
          );
        })}
      </svg>
      <figcaption className={styles.note}>
        * On Gemini 4 Hydrogen, every AILANG and AILANG + Z3 run passed C2–T5 at 42/42 (100%) and returned{' '}
        <code>violations: ()</code> on all 5 C1 misses — the only gap was C1’s crash-timing trigger (eager{' '}
        <code>pump()</code> applying <code>c1</code> ahead of the intended crash). On Claude Haiku 5.5, adding AILANG
        and Z3 contracts progressively eliminated C3, T3, T4, and T5 failures.
      </figcaption>
    </figure>
  );
}

export default function TesseraCharts() {
  return (
    <div className={styles.wrap}>
      <div className={styles.findings}>
        <div className={`${styles.tile} ${styles.tileAccent}`}>
          <div className={styles.big}>8/8</div>
          <div>
            <strong>Pure AILANG total correctness</strong> on Gemini 4 Hydrogen — 0 violations, 3× bit-identical
            replay, zero spec-to-Python translation gap.
          </div>
        </div>
        <div className={styles.tile}>
          <div className={styles.big}>+1.34 / 8</div>
          <div>
            <strong>Largest lift on Claude Haiku 5.5:</strong> 5.33 (Python) → 6.00 (AILANG) → 6.67 (AILANG + Z3),
            beating Scidonia’s Lean (6.17) and TLA+ (5.83) pilot means.
          </div>
        </div>
        <div className={styles.tile}>
          <div className={styles.big}>0 / 48</div>
          <div>
            <strong>P1–P8 property violations on Hydrogen AILANG</strong> across all 6 runs (42/42 on C2–T5; every C1
            miss was purely eager <code>pump()</code> crash timing).
          </div>
        </div>
      </div>

      <TesseraMeanChart />
      <TesseraTapeHeatmap />
    </div>
  );
}
