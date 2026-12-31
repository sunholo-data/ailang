import React from 'react';
import Link from '@docusaurus/Link';
import { ArrowRight } from 'lucide-react';

// Milliseconds, start-up included. The same numbers as the table in
// docs/guides/how-ailang-got-faster.md: change both together.
const RELEASE = 'v1.10.0';
const PROGRAMS = [
  { name: 'Function calls', what: 'fib(27), naive recursion', first: 619, now: 17, python: 31 },
  { name: 'Number loop', what: 'one million steps', first: 1072, now: 19, python: 36 },
  { name: 'Lists', what: 'map, filter and foldl over 5,000 numbers, 40 times', first: 954, now: 21, python: 32 },
];

export default function SpeedSection() {
  return (
    <section className="speed-section" id="speed">
      <div className="speed-container">
        <h2 className="speed-title">Fast, and getting faster</h2>
        <p className="speed-subtitle">
          AILANG compiles your program to bytecode, and its busiest calculations to machine code while it runs.
          You change nothing.
        </p>
        <div className="speed-grid">
          {PROGRAMS.map((p) => (
            <div key={p.name} className="speed-card">
              <h3 className="speed-name">{p.name}</h3>
              <p className="speed-what">{p.what}</p>
              <p className="speed-factor">{Math.round(p.first / p.now)}×</p>
              <p className="speed-factor-label">as fast as AILANG v1.0.0</p>
              <dl className="speed-times">
                {[
                  ['v1.0.0', p.first],
                  [RELEASE, p.now],
                  ['Python 3.14', p.python],
                ].map(([label, ms]) => (
                  <div key={label} className={label === RELEASE ? 'speed-now' : undefined}>
                    <dt>{label}</dt>
                    <dd>{ms.toLocaleString('en-US')} ms</dd>
                  </div>
                ))}
              </dl>
            </div>
          ))}
        </div>
        <p className="speed-note">
          Small programs that only calculate, start-up included, on an Apple M4 Max. Larger programs vary, and one that waits
          for files, the network or an AI model gains little.
        </p>
        <Link to="/docs/guides/how-ailang-got-faster" className="speed-link">
          All releases, the programs and the method <ArrowRight size={16} />
        </Link>
      </div>
      <style>{`
        .speed-section {
          padding: 4rem 2rem;
          text-align: center;
          background: var(--ifm-background-color);
          border-bottom: 1px solid var(--ifm-color-emphasis-200);
        }
        .speed-container { max-width: 1200px; margin: 0 auto; }
        .speed-title { font-size: 2rem; font-weight: 700; margin: 0 0 0.5rem; }
        .speed-subtitle {
          font-size: 1.05rem;
          color: var(--ifm-color-content-secondary);
          margin: 0 auto 2.5rem;
          max-width: 720px;
        }
        .speed-grid {
          display: grid;
          grid-template-columns: repeat(3, 1fr);
          gap: 1.25rem;
        }
        @media (max-width: 900px) {
          .speed-grid { grid-template-columns: 1fr; }
        }
        .speed-card {
          display: flex;
          flex-direction: column;
          padding: 1.5rem;
          border: 1px solid var(--ifm-color-emphasis-200);
          border-radius: 12px;
          background: var(--ifm-background-surface-color);
        }
        .speed-name { font-size: 1.1rem; font-weight: 600; margin: 0; }
        .speed-what { font-size: 0.85rem; color: var(--ifm-color-content-secondary); margin: 0.25rem 0 0; }
        .speed-factor {
          font-size: 3rem;
          font-weight: 800;
          line-height: 1;
          color: var(--ifm-color-primary);
          margin: auto 0 0;
          padding-top: 1rem;
        }
        .speed-factor-label { font-size: 0.9rem; margin: 0.25rem 0 1rem; }
        .speed-times { margin: 0; font-size: 0.9rem; font-variant-numeric: tabular-nums; }
        .speed-times > div {
          display: flex;
          justify-content: space-between;
          padding: 0.35rem 0;
          border-top: 1px solid var(--ifm-color-emphasis-200);
        }
        .speed-times dt { font-weight: 400; margin: 0; }
        .speed-times dd { margin: 0; }
        .speed-times .speed-now dt, .speed-times .speed-now dd { font-weight: 700; }
        .speed-note {
          font-size: 0.85rem;
          color: var(--ifm-color-content-secondary);
          margin: 1.5rem auto 1rem;
          max-width: 720px;
        }
        .speed-link { display: inline-flex; align-items: center; gap: 0.35rem; font-weight: 600; }
      `}</style>
    </section>
  );
}
