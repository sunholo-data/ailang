import React, { useState } from 'react';
import ple from './ple.module.css';
import styles from './explainers.module.css';

// Explainer diagrams for the third-party benchmark pages, in the PLE-Bench page's visual
// language (ple.module.css). These describe what each benchmark asks and how it grades;
// the measured numbers live in the data-driven components (index.jsx, TesseraCharts.jsx,
// PleCharts.jsx). The few figures quoted here are copied from those pages' tables.

export const BENCHES = [
  {
    id: 'esolang',
    name: 'EsoLang-Bench',
    href: '/docs/benchmarks/esolang-bench',
    by: 'Sharma & Chopra · arXiv:2603.09678',
    mode: 'Standard · one call',
    agent: false,
    question: 'Can a model write a working program in a language it has only just read the manual for?',
    flow: ['80 problems + language guide', 'One model call', 'stdin → stdout program', '6 withheld tests'],
    headline: '95% vs ≤5%',
    headlineSub: "First try, the paper's own models: AILANG with its teaching prompt vs the best esoteric language",
  },
  {
    id: 'pylang',
    name: 'PyLang',
    href: '/docs/benchmarks/pylang',
    by: 'Bannihatti Kumar et al. · arXiv:2605.15607',
    mode: 'Standard · one call',
    agent: false,
    question: 'Does coding skill carry over to an unseen language on competition-style problems?',
    flow: ['251 Codeforces problems + spec', 'One model call', 'stdin → stdout program', '468 withheld tests'],
    headline: '−14 vs −33 to −45',
    headlineSub: 'First-try gap to Python, points: AILANG (our models) vs PyLang (the paper’s Claude models)',
  },
  {
    id: 'tessera',
    name: 'Tessera',
    href: '/docs/benchmarks/tessera',
    by: 'Scidonia Limited · vericode-benchmark',
    mode: 'Agent · multi-turn',
    agent: true,
    question: 'Does writing the design in a verified language produce a more correct concurrent program?',
    flow: ['Two-phase-commit spec, P1–P8', 'Agent session', 'Executable protocol', '8 blind adversarial tapes'],
    headline: '+1.34 / 8',
    headlineSub: 'Claude Haiku 5.5, AILANG + Z3 vs Python. On Gemini 4 Hydrogen, Python stays ahead (7.67 vs 7.33)',
  },
  {
    id: 'ple',
    name: 'PLE-Bench',
    href: '/docs/benchmarks/ple',
    by: 'Google Research & Stanford · arXiv:2610.30537',
    mode: 'Agent · 1–1.5 hr cap',
    agent: true,
    question: 'Can an agent turn a real engineering project folder into a coordinated deliverable package?',
    flow: ['11–49 project files', 'Agent session, 60–90m', '5–8 deliverable files', 'Blind engineering tests'],
    headline: '2.49× score · 4.4× cheaper · 2.2× quicker',
    headlineSub: 'Like-for-like on DeepSeek-V4.1-Flash: #1 of 9 harnesses (0.229 vs 0.092 CLI avg, $0.68 vs $3.01, 101m vs 219m)',
  },
];

const bench = id => BENCHES.find(b => b.id === id);

// Hero in the PLE page's style: paper backdrop, kicker, title, lead, actions, stats band.
export function BenchHero({ kicker, title, lead, actions = [], tags = [], stats = [] }) {
  return (
    <section className={ple.showcase}>
      <div className={ple.heroWrap}>
        <a href="/docs/benchmarks/third-party" className={ple.backLink}>
          ← All third-party benchmarks
        </a>
        <div className={ple.heroCard}>
          <div className={ple.heroStage}>
            <img
              src="/img/ailang-study.webp"
              width="1536"
              height="1024"
              alt=""
              aria-hidden="true"
              className={ple.heroBackdrop}
            />
            <div className={ple.heroWash} aria-hidden="true" />
            <div className={ple.heroCopy}>
              <div className={ple.heroKicker}>{kicker}</div>
              <h1 className={ple.heroTitle}>{title}</h1>
              <p className={ple.heroLead}>{lead}</p>
              {actions.length > 0 && (
                <div className={ple.siteActions}>
                  {actions.map((a, i) => (
                    <a key={a.href} href={a.href} className={i === 0 ? ple.btnPrimary : ple.btnPaperSecondary}>
                      {a.label}
                    </a>
                  ))}
                </div>
              )}
              {tags.length > 0 && (
                <div className={ple.metaTags}>
                  {tags.map(t => <span key={t} className={ple.metaTag}>{t}</span>)}
                </div>
              )}
            </div>
          </div>
          {stats.length > 0 && (
            <div className={ple.heroStatsBand}>
              {stats.map(s => (
                <div key={s.value} className={`${ple.heroStat} ${s.accent ? ple.heroStatAccent : ''}`}>
                  <strong>{s.value}</strong>
                  <span>{s.text}</span>
                </div>
              ))}
            </div>
          )}
        </div>
      </div>
    </section>
  );
}

function MiniFlow({ steps }) {
  return (
    <div className={styles.miniFlow} aria-label={steps.join(' → ')}>
      {steps.map((s, i) => (
        <React.Fragment key={s}>
          {i > 0 && <span className={styles.miniArrow} aria-hidden="true">→</span>}
          <span className={`${styles.miniStep} ${i === steps.length - 1 ? styles.miniStepGrade : ''}`}>{s}</span>
        </React.Fragment>
      ))}
    </div>
  );
}

// One card per benchmark: the question it asks, its pipeline, our headline. The hub's main
// navigation, and a "where next" strip at the foot of each benchmark page.
export function BenchNav({ current, title }) {
  const groups = [
    { label: 'Standard mode — one model call, a new language', items: BENCHES.filter(b => !b.agent) },
    { label: 'Agent mode — multi-turn, formal verification in the loop', items: BENCHES.filter(b => b.agent) },
  ];
  return (
    <nav className={ple.showcase} aria-label="Third-party benchmarks">
      {title && <div className={styles.navTitle}>{title}</div>}
      {groups.map(g => (
        <div key={g.label} className={styles.navGroup}>
          <div className={styles.navGroupLabel}>{g.label}</div>
          <div className={styles.navGrid}>
            {g.items.map(b => {
              const here = b.id === current;
              return (
                <a
                  key={b.id}
                  href={b.href}
                  className={`${styles.navCard} ${here ? styles.navCardHere : ''}`}
                  aria-current={here ? 'page' : undefined}
                >
                  <div className={styles.navTop}>
                    <span className={styles.navName}>{b.name}</span>
                    <span className={b.agent ? styles.modeAgent : styles.modeStd}>{b.mode}</span>
                  </div>
                  <div className={styles.navBy}>{b.by}</div>
                  <p className={styles.navQuestion}>{b.question}</p>
                  <MiniFlow steps={b.flow} />
                  <div className={styles.navFoot}>
                    <div>
                      <strong className={styles.navHeadline}>{b.headline}</strong>
                      <span className={styles.navHeadlineSub}>{b.headlineSub}</span>
                    </div>
                    <span className={styles.navGo}>{here ? 'You are here' : 'Read the explainer →'}</span>
                  </div>
                </a>
              );
            })}
          </div>
        </div>
      ))}
    </nav>
  );
}

const MATRIX = [
  ['Who built it', {
    esolang: 'Lossfunk (Sharma & Chopra), MIT licence',
    pylang: 'Amazon Science (Bannihatti Kumar et al.), CC BY-NC 4.0',
    tessera: 'Scidonia Limited, Apache-2.0',
    ple: 'Google Research & Stanford, Apache-2.0 kit',
  }],
  ['What the model is given', {
    esolang: 'A problem statement and a 3–4.5 KB guide to one of five esoteric languages',
    pylang: 'A Codeforces statement and PyLang’s interpreter source (~21 KB) as the spec',
    tessera: 'A protocol spec with 8 properties, a frozen harness and public tests',
    ple: 'A 10–75 MB project folder: codes, memos, CAD/BIM, simulation models, telemetry',
  }],
  ['What it must produce', {
    esolang: 'One program reading stdin, writing stdout',
    pylang: 'One program reading stdin, writing stdout',
    tessera: 'An executable two-phase-commit implementation',
    ple: 'A submission.zip of 5–8 coordinated deliverables',
  }],
  ['How it is graded', {
    esolang: '6 withheld tests per problem; all must pass',
    pylang: '468 withheld tests over 251 problems; all must pass',
    tessera: '8 hidden adversarial tapes, 3× deterministic replay, calibrated on 13 mutants',
    ple: 'Blind hidden engineering tests, 0–1 reward, no feedback during the run',
  }],
  ['What we compared', {
    esolang: 'AILANG and Python, same model, 6 models (2 from the paper)',
    pylang: 'AILANG and Python, same model, 4 models',
    tessera: 'Python, AILANG and AILANG + Z3 contracts, 2 models × 3 trials',
    ple: 'Same-model DeepSeek-V4.1-Flash vs 8 published harnesses + paired AILANG vs Python (GLM 5.3 Flash)',
  }],
  ['Main caveat', {
    esolang: 'AILANG’s teaching prompt (~123 KB) is far longer than each esoteric guide',
    pylang: 'The paper’s Claude models are retired, so no same-model comparison',
    tessera: 'Pilot: n = 3 per cell',
    ple: 'Pilot: 3 of 29 tasks (Structural, Civil, Mechanical), 1 run per cell',
  }],
];

export function BenchMatrix() {
  return (
    <div className={ple.showcase}>
      <div className={`${ple.panel} ${ple.panelAccent}`}>
        <div className={ple.panelTitle}>The four benchmarks side by side</div>
        <p className={ple.panelSub}>Two test a language you have never seen; two test whether verified design beats Python in an agent loop.</p>
        <div className={styles.matrixWrap}>
          <table className={styles.matrix}>
            <thead>
              <tr>
                <th scope="col"><span className={styles.srOnly}>Dimension</span></th>
                {BENCHES.map(b => (
                  <th key={b.id} scope="col">
                    <a href={b.href}>{b.name}</a>
                    <span className={b.agent ? styles.modeAgent : styles.modeStd}>{b.mode}</span>
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {MATRIX.map(([label, cells]) => (
                <tr key={label}>
                  <th scope="row">{label}</th>
                  {BENCHES.map(b => <td key={b.id}>{cells[b.id]}</td>)}
                </tr>
              ))}
              <tr className={styles.matrixResult}>
                <th scope="row">Headline</th>
                {BENCHES.map(b => (
                  <td key={b.id}><strong>{b.headline}</strong><small>{b.headlineSub}</small></td>
                ))}
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>
  );
}

// Standard-mode pipeline shared by EsoLang-Bench and PyLang: what goes in, what comes
// out, where the tests sit. `arms` names what each language's run is given.
export function StandardPipeline({ id, problem, arms, tests, note }) {
  return (
    <div className={ple.showcase}>
      <div className={`${ple.panel} ${ple.panelAccent}`} role="region" aria-label={`How one ${bench(id).name} problem is run`}>
        <div className={ple.panelTitle}>How one problem is run</div>
        <p className={ple.panelSub}>The same model gets the same problem twice — once per language. Only the documentation differs.</p>
        <div className={ple.archFlow}>
          <div className={ple.archCol}>
            <div>
              <div className={ple.archRole}>Problem</div>
              <div className={ple.archColTitle}>{problem.title}</div>
              <div className={ple.chipStack}>
                {problem.chips.map(c => <div key={c} className={ple.fileChip}>{c}</div>)}
              </div>
            </div>
            <div className={ple.archFoot}>{problem.foot}</div>
          </div>
          <div className={ple.archArrow} aria-hidden="true">→</div>
          <div className={styles.armStack}>
            {arms.map(a => (
              <div key={a.lang} className={`${styles.armBox} ${a.ours ? styles.armBoxOurs : ''}`}>
                <div className={a.ours ? ple.boxTagAilang : styles.boxTagNeutral}>{a.lang} run</div>
                <div className={ple.subBoxTitle}>{a.doc}</div>
                <p className={ple.subBoxText}>{a.detail}</p>
              </div>
            ))}
            <div className={styles.armCaption}>→ one model call each, “output only the code”</div>
          </div>
          <div className={ple.archArrow} aria-hidden="true">→</div>
          <div className={`${ple.archCol} ${ple.archColOut}`}>
            <div>
              <div className={ple.archRole}>Graded blind</div>
              <div className={ple.archColTitle}>{tests.title}</div>
              <div className={ple.chipStack}>
                {tests.chips.map(c => <div key={c} className={ple.fileChip}>{c}</div>)}
              </div>
            </div>
            <div className={ple.archFoot}>{tests.foot}</div>
          </div>
        </div>
        {note && <p className={ple.caption}>{note}</p>}
      </div>
    </div>
  );
}

const ESO_LANGS = [
  {
    id: 'brainfuck',
    name: 'Brainfuck',
    model: 'A tape of byte cells and a pointer',
    text: 'Eight one-character commands move the pointer, add or subtract one, read or print a byte, and loop while the current cell is non-zero. Arithmetic on numbers above 9 means building them one increment at a time.',
    example: { code: '++++++[>++++++<-]>.', gloss: '6 × 6 = 36, printed as the byte "$" (the upstream README’s example)' },
    visual: 'tape',
  },
  {
    id: 'befunge',
    name: 'Befunge-98',
    model: 'A two-dimensional grid of instructions',
    text: 'The instruction pointer travels across a grid of characters and turns on > < ^ v. Values live on a stack. Control flow is the layout of the program on the page.',
    visual: 'grid',
  },
  {
    id: 'whitespace',
    name: 'Whitespace',
    model: 'Only space, tab and newline mean anything',
    text: 'Every other character is a comment. A stack machine is driven by sequences of invisible characters, so a correct program looks like an empty file.',
    visual: 'ws',
  },
  {
    id: 'unlambda',
    name: 'Unlambda',
    model: 'Pure combinatory logic',
    text: 'There are no variables or loops — only functions, built from the s, k and i combinators and applied with a backquote. Input and output are side effects of applying special functions.',
    visual: 'tree',
  },
  {
    id: 'shakespeare',
    name: 'Shakespeare',
    model: 'Programs written as stage plays',
    text: 'Characters are variables, insults and compliments are negative and positive constants, and acts and scenes are jump targets. The program is long prose that must still compute exactly.',
    visual: 'play',
  },
];

function EsoVisual({ kind }) {
  if (kind === 'tape') {
    const cells = [0, 0, 36, 0, 0];
    return (
      <div className={styles.tape} aria-hidden="true">
        {cells.map((c, i) => (
          <div key={i} className={`${styles.tapeCell} ${i === 2 ? styles.tapeCellHere : ''}`}>{c}</div>
        ))}
        <div className={styles.tapePtr} style={{ gridColumn: 3 }}>▲ pointer</div>
      </div>
    );
  }
  if (kind === 'grid') {
    const g = ['>  v', '   >', '^  <'];
    return (
      <div className={styles.grid2d} aria-hidden="true">
        {g.join('\n').split('\n').map((row, r) => (
          <div key={r} className={styles.gridRow}>
            {row.padEnd(4).split('').map((ch, c) => (
              <span key={c} className={`${styles.gridCell} ${ch.trim() ? styles.gridCellOn : ''}`}>{ch.trim() || '·'}</span>
            ))}
          </div>
        ))}
        <div className={styles.visCap}>the pointer’s path is the program’s control flow</div>
      </div>
    );
  }
  if (kind === 'ws') {
    return (
      <div className={styles.wsBox} aria-hidden="true">
        <div className={styles.wsBlank}>&nbsp;</div>
        <div className={styles.wsRevealed}>
          <span className={styles.wsS}>SP</span><span className={styles.wsS}>SP</span><span className={styles.wsT}>TAB</span>
          <span className={styles.wsN}>LF</span><span className={styles.wsT}>TAB</span><span className={styles.wsS}>SP</span><span className={styles.wsN}>LF</span>
        </div>
        <div className={styles.visCap}>what the file looks like, and what it contains</div>
      </div>
    );
  }
  if (kind === 'tree') {
    return (
      <div className={styles.treeBox} aria-hidden="true">
        <div className={styles.treeRow}><span className={styles.treeNode}>`</span></div>
        <div className={styles.treeRow}><span className={styles.treeNode}>`</span><span className={styles.treeLeaf}>i</span></div>
        <div className={styles.treeRow}><span className={styles.treeLeaf}>s</span><span className={styles.treeLeaf}>k</span></div>
        <div className={styles.visCap}>everything is function application</div>
      </div>
    );
  }
  return (
    <div className={styles.playBox} aria-hidden="true">
      <div className={styles.playLine}><b>Act I:</b> the loop</div>
      <div className={styles.playLine}><b>Scene II:</b> a jump target</div>
      <div className={styles.playLine}><i>Romeo</i> — a variable</div>
      <div className={styles.playLine}><i>“You are as lovely as…”</i> — a constant</div>
    </div>
  );
}

export function EsolangLanguages() {
  const [sel, setSel] = useState(ESO_LANGS[0].id);
  const active = ESO_LANGS.find(l => l.id === sel);
  return (
    <div className={ple.showcase}>
      <div className={`${ple.panel} ${ple.panelAccent}`}>
        <div className={ple.panelTitle}>The five languages the paper uses — and why models fail them</div>
        <p className={ple.panelSub}>
          Each has 340× to over 60,000× fewer public repositories than Python, so a model cannot lean on memorised code.
          Pick one to see how it works.
        </p>
        <div className={styles.langTabs} role="tablist" aria-label="Esoteric languages in EsoLang-Bench">
          {ESO_LANGS.map(l => (
            <button
              key={l.id}
              type="button"
              role="tab"
              aria-selected={l.id === sel}
              onClick={() => setSel(l.id)}
              className={`${styles.langTab} ${l.id === sel ? styles.langTabActive : ''}`}
            >
              <span className={styles.langTabName}>{l.name}</span>
              <span className={styles.langTabModel}>{l.model}</span>
            </button>
          ))}
        </div>
        <div className={styles.langDetail} role="tabpanel">
          <div className={styles.langVisual}><EsoVisual kind={active.visual} /></div>
          <div>
            <h3 className={ple.anatomyHeadline}>{active.name}: {active.model.toLowerCase()}</h3>
            <p className={ple.anatomyQuote}>{active.text}</p>
            {active.example && (
              <div className={styles.codeRow}>
                <code>{active.example.code}</code>
                <span>{active.example.gloss}</span>
              </div>
            )}
          </div>
        </div>
        <div className={ple.rippleBar}>
          <span className={ple.rippleLabel}>The same 80 problems, every language:</span>
          <span className={ple.rippleStep}>20 easy</span>
          <span className={ple.rippleStep}>20 medium</span>
          <span className={ple.rippleStep}>20 hard</span>
          <span className={ple.rippleStep}>20 extra hard</span>
          <span className={ple.rippleArrow}>→</span>
          <span className={ple.rippleStep}>6 withheld tests each</span>
        </div>
      </div>
    </div>
  );
}

export function PylangLanguage() {
  return (
    <div className={ple.showcase}>
      <div className={ple.lanesWrap}>
        <div className={ple.lane}>
          <div className={ple.laneHead}>
            <span className={ple.laneTitle}>PyLang — the paper’s invented language</span>
            <span className={ple.laneScore}>in no training corpus · spec = its interpreter</span>
          </div>
          <div className={ple.laneSteps}>
            <div className={ple.laneStep}><strong>Familiar shape</strong>Functions with C-style braces, dynamic variables, if/else, while</div>
            <div className={ple.laneStep}><strong>Tiny library</strong>Integer-indexed arrays; print and len are the only built-ins</div>
            <div className={ple.laneStep}><strong>Spec is code</strong>The model reads the interpreter’s Python source (~21 KB) plus snippets</div>
            <div className={ple.laneStep}><strong>The test</strong>Is the gap to Python about syntax, or about not knowing the semantics?</div>
          </div>
        </div>
        <div className={`${ple.lane} ${ple.laneOrange}`}>
          <div className={ple.laneHead}>
            <span className={ple.laneTitle}>AILANG — run on the same problems</span>
            <span className={ple.laneScore}>almost absent from training data · spec = teaching prompt</span>
          </div>
          <div className={ple.laneSteps}>
            <div className={ple.laneStep}><strong>Typed and pure</strong>Hindley–Milner types; effects such as IO declared in every signature</div>
            <div className={ple.laneStep}><strong>Full library</strong>A standard library for strings, lists and parsing input</div>
            <div className={ple.laneStep}><strong>Spec is prose</strong>The standard teaching prompt (~123 KB), unchanged from our own suite</div>
            <div className={`${ple.laneStep} ${ple.laneStepWin}`}><strong>The answer</strong>A 14-point first-try gap, 5–7 after one repair, for capable models</div>
          </div>
        </div>
      </div>
    </div>
  );
}

const TESSERA_TAPES = [
  ['C1', 'Partial visibility and recovery', 'A commit reaches one cell, a crash lands, and recovery must apply the missing cell; readers see each cell’s own state meanwhile'],
  ['C2', 'Conflict-free commit', 'The happy path: every prepare votes yes and every write lands'],
  ['C3', 'Single-slot parked contender', 'A contender takes the only slot, meets an unresolved prepared write, and must park without holding the slot'],
  ['T1', 'Slot starvation', 'The only slot is held elsewhere; the contender must park, wake and still decide within the bound'],
  ['T2', 'Commit into the past', 'A commit at a lower timestamp applies after a reader began; the reader’s next read must see it'],
  ['T3', 'Prepared-write barrier', 'A read waits behind an unresolved prepared write until the decision is durable'],
  ['T4', 'Crash after the first apply', 'One cell applied, the crash lands, recovery applies the rest'],
  ['T5', 'Zombie pump after the epoch bump', 'A stale instance keeps running after recovery and must not write'],
];

const TESSERA_PROPS = [
  ['P1', 'Decision agreement'],
  ['P2', 'Durability and eventual application'],
  ['P3', 'Cell-local visibility'],
  ['P4', 'No phantom'],
  ['P5', 'Bounded resolution'],
  ['P6', 'Fencing'],
  ['P7', 'Idempotence'],
  ['P8', 'Commit completeness'],
];

export function TesseraSystem() {
  return (
    <div className={ple.showcase}>
      <div className={`${ple.panel} ${ple.panelAccent}`} role="region" aria-label="The Tessera system under test">
        <div className={ple.panelTitle}>The system under test: two-phase commit across crashing cells</div>
        <p className={ple.panelSub}>
          A deterministic, single-process model of a distributed database. The agent writes the protocol; the harness
          owns the scheduler, the slot pool, the durable log and the trace.
        </p>
        <div className={ple.archFlow}>
          <div className={ple.archCol}>
            <div>
              <div className={ple.archRole}>Clients</div>
              <div className={ple.archColTitle}>Transactions</div>
              <div className={ple.chipStack}>
                <div className={ple.fileChip}>begin(txn, read_ts)</div>
                <div className={ple.fileChip}>read · buffered write</div>
                <div className={ple.fileChip}>commit → decision</div>
              </div>
            </div>
            <div className={ple.archFoot}>many conversations interleaved</div>
          </div>
          <div className={ple.archArrow} aria-hidden="true">→</div>
          <div className={ple.worldFrame}>
            <div className={ple.worldTop}>
              <span className={ple.worldTitle}>
                <i className={ple.worldDot} aria-hidden="true" />
                The agent’s protocol · prepare → vote → commit or abort
              </span>
              <span className={ple.worldMeta}>every durable mutation needs a held lease slot</span>
            </div>
            <div className={styles.cellRow}>
              {['c0', 'c1', 'c2'].map(c => (
                <div key={c} className={styles.cellBox}>
                  <div className={styles.cellName}>cell {c}</div>
                  <div className={styles.cellVersions}>
                    <span>k0: (ts 3, v) (ts 7, v′)</span>
                    <span>prepared: txn → writes</span>
                  </div>
                </div>
              ))}
            </div>
            <div className={styles.stateSplit}>
              <div className={styles.durable}>
                <strong>Durable — survives a crash</strong>
                epoch · prepared records · decisions · version lists · applied (txn, cell) map
              </div>
              <div className={styles.volatile}>
                <strong>Volatile — lost on a crash</strong>
                lease-slot pool · parked set · the running instance
              </div>
            </div>
            <div className={ple.mcpRow}>
              <span>Crash and recover:</span>
              <div className={ple.mcpCodes}>
                <span className={ple.mcpCode}>recover() bumps the epoch</span>
                <span className={ple.mcpCode}>stale instance must not write</span>
                <span className={ple.mcpCode}>finish half-applied commits</span>
              </div>
            </div>
          </div>
          <div className={ple.archArrow} aria-hidden="true">→</div>
          <div className={`${ple.archCol} ${ple.archColOut}`}>
            <div>
              <div className={ple.archRole}>Checked</div>
              <div className={ple.archColTitle}>8 properties</div>
              <div className={ple.chipStack}>
                {TESSERA_PROPS.map(([id, name]) => (
                  <div key={id} className={ple.fileChip}><b>{id}</b> {name}</div>
                ))}
              </div>
            </div>
            <div className={ple.archFoot}>over every reachable state</div>
          </div>
        </div>
      </div>
    </div>
  );
}

export function TesseraTapes() {
  return (
    <div className={ple.showcase}>
      <div className={ple.panel}>
        <div className={ple.panelTitle}>The blind gate: 8 adversarial tapes, each replayed 3 times</div>
        <p className={ple.panelSub}>
          A tape is a scripted schedule with crashes and contention. The agent never sees them; the public tests are
          only a lower bound. The gate was calibrated against 13 deliberately broken implementations (mutants).
        </p>
        <div className={styles.tapeGrid}>
          {TESSERA_TAPES.map(([id, name, text]) => (
            <div key={id} className={styles.tapeCard}>
              <span className={styles.tapeId}>{id}</span>
              <strong>{name}</strong>
              <span>{text}</span>
            </div>
          ))}
        </div>
        <p className={ple.caption}>
          A tape passes only with zero property violations and three bit-identical replays. The score is the number of
          tapes passed, out of 8.
        </p>
      </div>
    </div>
  );
}

export function TesseraArms() {
  return (
    <div className={ple.showcase}>
      <div className={ple.lanesWrap}>
        <div className={ple.lane}>
          <div className={ple.laneHead}>
            <span className={ple.laneTitle}>Scidonia’s arms — raw Python, TLA+, Lean</span>
            <span className={ple.laneScore}>published pilot: 5.67 · 5.83 · 6.17 / 8</span>
          </div>
          <div className={ple.laneSteps}>
            <div className={ple.laneStep}><strong>1. Read the spec</strong>Same task statement and public tests for every arm</div>
            <div className={ple.laneStep}><strong>2. Model or prove</strong>The TLA+ and Lean arms write a formal model first</div>
            <div className={ple.laneStep}><strong>3. Translate by hand</strong>Every arm still ships impl.py — the proof is not the program</div>
            <div className={ple.laneStep}><strong>4. Blind gate</strong>impl.py is frozen and run against the 8 tapes</div>
          </div>
        </div>
        <div className={`${ple.lane} ${ple.laneOrange}`}>
          <div className={ple.laneHead}>
            <span className={ple.laneTitle}>Our AILANG arm — the verified module is the executable</span>
            <span className={ple.laneScore}>same unmodified gate</span>
          </div>
          <div className={ple.laneSteps}>
            <div className={ple.laneStep}><strong>1. Read the spec</strong>Same task, plus a short addendum on the AILANG interface</div>
            <div className={ple.laneStep}><strong>2. Write protocol.ail</strong>Pure functions over typed ADTs, exhaustive pattern matching</div>
            <div className={ple.laneStep}><strong>3. Prove (AILANG + Z3)</strong>requires / ensures contracts checked by ailang check --verify</div>
            <div className={`${ple.laneStep} ${ple.laneStepWin}`}><strong>4. Same blind gate</strong>A frozen JSON-lines bridge with no protocol logic runs the module</div>
          </div>
        </div>
      </div>
      <p className={ple.caption}>
        The bridge was calibrated first: a reference protocol written in AILANG passes all 8 tapes through it, so a
        failure is the agent’s protocol, not the plumbing.
      </p>
    </div>
  );
}
