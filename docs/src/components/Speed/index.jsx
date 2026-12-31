import React, { useEffect, useRef, useState } from 'react';
import Link from '@docusaurus/Link';
import { ArrowRight } from 'lucide-react';
import data from '../../data/speed.json';
import { STABLE_RELEASE } from '../../constants/version';
import ReleaseTrend from './ReleaseTrend';
import './speed.css';

// Every number here comes from speed.json, which `make speed-figures` writes.
const ms = (n) => `${n.toLocaleString('en-US')} ms`;
const SLOWDOWN = 40; // the race runs this many times slower than real time

export function SpeedView({ figures = data, stable = STABLE_RELEASE }) {
  const ref = useRef(null);
  const [round, setRound] = useState(0);
  const { release, python, large } = figures;
  const first = figures.releases[0].version;
  const programs = figures.small.filter((p) => p.id !== 'word');
  const longest = Math.max(...programs.flatMap((p) => [p.ms[release], p.ms.python]));
  const slower = large.filter((p) => p.ailang > p.python).length;

  // The bars are complete without JavaScript. The race starts when they come into view.
  useEffect(() => {
    if (!ref.current || typeof IntersectionObserver === 'undefined') return undefined;
    const seen = new IntersectionObserver((entries) => {
      if (entries.some((e) => e.isIntersecting)) {
        setRound(1);
        seen.disconnect();
      }
    }, { threshold: 0.3 });
    seen.observe(ref.current);
    return () => seen.disconnect();
  }, []);

  const lane = (label, value, series) => (
    <div className="speed-lane">
      <span className="speed-lane-name"><i className={`speed-key ${series}`} />{label}</span>
      <span className="speed-track">
        <span
          key={round}
          className={`speed-bar ${series}${round ? ' is-racing' : ''}`}
          style={{ width: `${(value / longest) * 100}%`, animationDuration: `${value * SLOWDOWN}ms` }}
        />
      </span>
      <span className="speed-lane-value">{ms(value)}</span>
    </div>
  );

  return (
    <section className="speed-section" id="speed">
      <div className="speed-container">
        <h2 className="speed-title">Fast, and getting faster</h2>
        <p className="speed-subtitle">
          AILANG compiles your program to bytecode, and its busiest calculations to machine code while it runs.
          You change nothing.
        </p>
        <div className="speed-grid" ref={ref}>
          {programs.map((p) => (
            <div key={p.id} className="speed-card">
              <h3 className="speed-name">{p.name}</h3>
              <p className="speed-what">{p.what}</p>
              {lane(`AILANG ${release}`, p.ms[release], 'is-ailang')}
              {lane(`Python ${python}`, p.ms.python, 'is-python')}
              <p className="speed-gain">
                <strong>{Math.round(p.ms[first] / p.ms[release])}×</strong> as fast as AILANG {first}
              </p>
              <ReleaseTrend program={p} releases={figures.releases} python={python} />
            </div>
          ))}
        </div>
        <p className="speed-note">
          Shorter is faster. The race runs {SLOWDOWN} times slower than real time.{' '}
          <button type="button" className="speed-again" onClick={() => setRound((n) => n + 1)}>Race again</button>
        </p>
        <p className="speed-honest">
          These are small programs that only calculate, start-up included. Of {large.length} larger ones,{' '}
          <strong>{slower} are still slower than Python</strong>, and a program that waits for files, the network or an AI
          model gains little.
        </p>
        <Link to="/docs/guides/how-ailang-got-faster" className="speed-link">
          See every result, including the slow ones <ArrowRight size={16} />
        </Link>
        <p className="speed-note">
          Measured on {release} on {figures.measured}, {figures.cpu}.
          {stable !== release && ` The latest release is ${stable}, which is not measured yet.`}
        </p>
      </div>
    </section>
  );
}

export default function SpeedSection() {
  return <SpeedView />;
}
