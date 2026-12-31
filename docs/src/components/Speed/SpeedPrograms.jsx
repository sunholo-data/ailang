import React from 'react';
import data from '../../data/speed.json';
import { STABLE_RELEASE } from '../../constants/version';
import './speed.css';

// Bars leave a centre line, where both take the same time. Log scale, so that
// twice as fast and half as fast are equally long.
export default function SpeedPrograms({ figures = data, stable = STABLE_RELEASE }) {
  const rows = figures.large
    .map((p) => ({ ...p, ratio: p.python / p.ailang }))
    .sort((a, b) => b.ratio - a.ratio);
  const reach = Math.max(...rows.map((p) => Math.abs(Math.log2(p.ratio))), 1);

  return (
    <figure className="speed-programs">
      <p className="speed-legend">
        <span><i className="speed-key is-python" />Python is faster</span>
        <span><i className="speed-key is-ailang" />AILANG {figures.release} is faster</span>
      </p>
      {rows.map((p) => {
        const wins = p.ratio >= 1;
        const factor = wins ? p.ratio : 1 / p.ratio;
        const bar = (
          <span
            className={`speed-bar ${wins ? 'is-ailang' : 'is-python'}`}
            style={{ width: `${(Math.abs(Math.log2(p.ratio)) / reach) * 78}%` }}
          />
        );
        const value = <span className="speed-factor">{factor.toFixed(1)}×</span>;
        return (
          <div
            key={p.name}
            className="speed-program"
            title={`${p.name}: AILANG ${p.ailang.toLocaleString('en-US')} ms, Python ${p.python.toLocaleString('en-US')} ms`}
          >
            <span className="speed-program-name">{p.name.split('/').pop()}</span>
            <span className="speed-half is-left">{!wins && <>{value}{bar}</>}</span>
            <span className="speed-half">{wins && <>{bar}{value}</>}</span>
          </div>
        );
      })}
      <figcaption>
        How many times as fast, log scale. Measured on {figures.release} on {figures.measured}.
        {stable !== figures.release && ` The latest release is ${stable}, which is not measured yet.`}
      </figcaption>
    </figure>
  );
}
