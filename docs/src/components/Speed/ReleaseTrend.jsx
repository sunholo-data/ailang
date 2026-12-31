import React from 'react';

const W = 300;
const H = 150;
const PAD = { left: 14, right: 14, top: 24, bottom: 24 };

// One program over the releases, against Python. Log scale: the first engine is
// 50 times slower, and a linear axis would hide where the line crosses Python.
export default function ReleaseTrend({ program, releases, python }) {
  const values = releases.map((r) => program.ms[r.version]);
  const all = [...values, program.ms.python].map(Math.log);
  const [low, high] = [Math.min(...all), Math.max(...all)];
  const x = (i) => PAD.left + (i * (W - PAD.left - PAD.right)) / Math.max(1, releases.length - 1);
  const y = (v) => PAD.top + ((high - Math.log(v)) * (H - PAD.top - PAD.bottom)) / (high - low || 1);
  const last = releases.length - 1;
  const py = y(program.ms.python);
  const summary = `${program.name}: ${releases.map((r, i) => `${r.version} ${values[i]} ms`).join(', ')}; Python ${program.ms.python} ms`;

  return (
    <figure className="speed-trend">
      <svg viewBox={`0 0 ${W} ${H}`} role="img" aria-label={summary}>
        <line className="speed-ref" x1={PAD.left} x2={W - PAD.right} y1={py} y2={py} />
        <text x={PAD.left} y={py - 6}>Python {python}</text>
        <polyline className="speed-line" points={values.map((v, i) => `${x(i)},${y(v)}`).join(' ')} />
        {values.map((v, i) => (
          <g key={releases[i].version}>
            <title>{`${releases[i].version}: ${v.toLocaleString('en-US')} ms`}</title>
            <circle className="speed-hit" cx={x(i)} cy={y(v)} r="16" />
            <circle className="speed-dot" cx={x(i)} cy={y(v)} r="4" />
          </g>
        ))}
        <text x={x(0)} y={y(values[0]) - 10}>{values[0].toLocaleString('en-US')} ms</text>
        <text x={x(0)} y={H - 4}>{releases[0].version}</text>
        <text x={x(last)} y={H - 4} textAnchor="end">{releases[last].version}</text>
      </svg>
      <figcaption>Time per release, log scale</figcaption>
    </figure>
  );
}
