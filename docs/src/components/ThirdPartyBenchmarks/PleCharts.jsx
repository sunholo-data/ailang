import React, { useState } from 'react';
import styles from './ple.module.css';

// Exact graded AILANG World episode results on Physical-Engineering's Last Exam (PLE-Bench,
// arXiv:2610.30537, Google Research & Stanford, Oct 2026) alongside published public-dev
// leaderboard figures from https://ple-bench.com/leaderboard?set=dev.
export const PLE_PILOT = {
  model: 'GLM 5.3 Flash (1-hour cap, AILANG World confined)',
  summary: {
    ailangMean: 0.2137,
    pythonMean: 0.1538,
    aggregateLiftPct: '+39.0%',
    meanDisciplineLiftPct: '+40.1%',
    avgListCostUsd: 0.74,
    pythonAvgListCostUsd: 0.63,
    avgTurnsAilang: 177,
    avgTurnsPython: 175,
    avgTokensMillions: 8.6,
    totalTokensMillions: 25.8,
    totalZ3Contracts: 48,
    totalWorldActions: 1083,
  },
  publishedBenchmarks: [
    {
      label: 'Sub-$1 open models (Qwen3 480B, Kimi K2, gpt-oss 120B, Gemma 4)',
      sub: '7 standard CLI harnesses · 6-hr cap (29 dev tasks)',
      score: 0.054,
      displayScore: '0.033–0.054',
      meta: '$0.08–$0.50 · ≤101m',
      kind: 'muted',
    },
    {
      label: 'Gemini 3.1 Pro (claude-code / agy)',
      sub: 'Published dev leaderboard · 6-hr cap',
      score: 0.135,
      displayScore: '0.135',
      meta: '$2.70–$4.61 · 19m',
      kind: 'muted',
    },
    {
      label: 'GLM 5.3 Flash — Python in our harness',
      sub: '3-discipline paired control · 1-hr cap',
      score: 0.154,
      displayScore: '0.154',
      meta: '$0.63 · ≤60m',
      kind: 'slate',
    },
    {
      label: 'DeepSeek-V4.1-Flash — 7 published CLI harnesses',
      sub: 'Published dev leaderboard (hermes → opencode; 3-disc mean 0.092) · 6-hr cap',
      score: 0.113,
      displayScore: '0.113 avg (0.047–0.221)',
      meta: '$2.00–$4.07 · 2.7–5.2h',
      kind: 'muted',
    },
    {
      label: 'DeepSeek-V4.1-Flash — native dsh harness',
      sub: 'DeepSeek native harness (3-disc mean 0.131; 29-task 0.170) · 6-hr cap',
      score: 0.17,
      displayScore: '0.131 3-disc (0.170 dev)',
      meta: '$5.12 · ~4.1h',
      kind: 'slate',
    },
    {
      label: 'GLM 5.3 Flash — AILANG harness (ours)',
      sub: 'Controlled Python vs AILANG pilot · 1-hr cap · 48 proved contracts',
      score: 0.214,
      displayScore: '0.214 (+39% vs Py)',
      meta: '$0.74 · ≤60m',
      kind: 'ours',
    },
    {
      label: 'DeepSeek-V4.1-Flash — AILANG harness (ours)',
      sub: 'Same-model 3-discipline sweep · 90m cap · 114 proved contracts',
      score: 0.229,
      displayScore: '0.229 (2.49× CLI avg)',
      meta: '$0.68 · ~1.7h',
      kind: 'ours',
    },
    {
      label: 'GLM 5.2 full flagship (7 CLI harnesses)',
      sub: 'Published dev leaderboard · 6-hr cap',
      score: 0.252,
      displayScore: '0.213–0.252',
      meta: '$12.71–$19.17 · ~1.8h',
      kind: 'muted',
    },
    {
      label: 'All 22 models · published harness average',
      sub: 'Includes Opus 5.5, Gemini 4 Neon & Carbon · 6-hr cap',
      score: 0.258,
      displayScore: '0.258',
      meta: '$6.35–$12.51 · ~52m',
      kind: 'muted',
    },
    {
      label: 'Frontier ceiling (Claude Opus 5.5 / Gemini 4 Neon)',
      sub: 'Published dev leaders · 6-hr cap (our next AILANG target)',
      score: 0.591,
      displayScore: '0.551–0.591',
      meta: '$8.84–$17.30 · ~53m',
      kind: 'slate',
    },
  ],
  disciplines: [
    {
      id: 'seismic-diaphragm-shear',
      shortLabel: 'Structural',
      shortSystem: 'Seismic roof diaphragm',
      discipline: 'Structural engineering',
      task: 'seismic-diaphragm-shear',
      image: '/img/ple-seismic-diaphragm.webp',
      imageAlt:
        'Cutaway architectural study of a multi-story precast roof diaphragm with perimeter chords and collector drag struts around an interior atrium opening transferring lateral seismic shear into walls.',
      imageCaption:
        'Perimeter chord beams, interior collector drag struts around the roof opening, and shear transfer into perimeter walls.',
      liftPct: '+34.6%',
      pythonReward: 0.1311,
      ailangReward: 0.1765,
      z3Proved: 14,
      publishedNote: 'Published 22-model Structural dev average: 0.168–0.178 ($6.35–$12.51/task)',
      brief:
        'Size multi-story seismic diaphragm chords, collectors, and shear transfers around floor openings while filtering out superseded draft addenda.',
      realWorldHeadline: 'What lateral seismic diaphragm design actually involves',
      realWorldSub:
        'An earthquake pushes each floor slab sideways like a deep horizontal beam — except a large roof cutout breaks the load path.',
      couplings: [
        {
          title: 'ASCE 7 lateral force distribution',
          text: 'Compute seismic response coefficient Cs, base shear, and story-by-story diaphragm design forces from hazard JSON & code PDFs.',
          accent: true,
        },
        {
          title: 'Load transfer around roof openings',
          text: 'Size perimeter tension/compression chords and interior collector drag struts to route shear past slab cutouts into walls.',
        },
        {
          title: '3 CAD disciplines to reconcile',
          text: 'Cross-check precast panel erection (.dxf), architectural roof (.dxf), and structural framing (.dxf) geometry.',
        },
        {
          title: 'Outdated revision traps in folder',
          text: 'Reject archived REV1 drawings and superseded draft criteria memos mixed into the 27-file workspace.',
        },
      ],
      ripple: ['Hazard JSON + 3× .dxf', 'Story shear & chord math', 'Opening drag struts', '2× .xlsx + .dxf + .json + .md'],
      inputTags: ['15 PDFs (codes & memos)', '3 AutoCAD .dxf plans', '5 .xlsx schedules', 'ASCE 7 JSON'],
      outputTags: [
        '2× .xlsx calc & register books',
        '1× .dxf CAD framing plan',
        '1× .json force record',
        '1× .md design report',
      ],
      scoreLine: 'Py 0.131 (263t, $1.00) → AILANG 0.176 (269t, $1.02)',
      arms: [
        {
          id: 'python',
          label: 'Python',
          runId: '65744f',
          reward: 0.1311,
          steps: 263,
          tokensM: 11.67,
          listCostUsd: 1.0,
          worldCalls: 442,
          z3Contracts: 0,
        },
        {
          id: 'ailang',
          label: 'AILANG',
          runId: 'da047e',
          reward: 0.1765,
          steps: 269,
          tokensM: 11.96,
          listCostUsd: 1.02,
          worldCalls: 385,
          z3Contracts: 14,
          badge: '+34.6% vs Python · 14 contracts proved',
        },
      ],
    },
    {
      id: 'frame-extension-method',
      shortLabel: 'Civil',
      shortSystem: 'Phased frame extension',
      discipline: 'Civil & construction engineering',
      task: 'frame-extension-method',
      image: '/img/ple-crane-extension.webp',
      imageAlt:
        'Architectural study of a phased multi-story steel frame extension beside an occupied building with ground-floor egress canopy, temporary diagonal shoring, and tower crane sweep radius.',
      imageCaption:
        'Tower-crane load-radius envelope, diagonal temporary shoring on partial bays, compact laydown yard, and protected occupant egress.',
      liftPct: '+35.8%',
      pythonReward: 0.2159,
      ailangReward: 0.2933,
      z3Proved: 16,
      publishedNote: 'Matches published GLM 5.2 (0.295 @ $19.17) & Gemini 3.8 Flash (0.293 @ $2.68) for $0.46',
      brief:
        'Sequence 42 zone-lifts (294 construction activities) next to an occupied building within crane reach, temporary shoring, and egress limits.',
      realWorldHeadline: 'What erecting a frame next to a live building actually involves',
      realWorldSub:
        'You cannot drop steel wherever it fits: the adjacent building stays occupied every day, the yard holds limited steel, and unbraced bays collapse.',
      couplings: [
        {
          title: '42 zone-lifts · 294 activities',
          text: 'Every column, beam, deck, and splice across 42 spatial zone-lifts must obey predecessor & crew concurrency rules.',
          accent: true,
        },
        {
          title: 'Tower-crane load-radius envelope',
          text: 'Heavy steel picks at far reach exceed crane tip capacity or violate swing rules over occupied zones.',
        },
        {
          title: 'Intermediate temporary shoring',
          text: 'Partial bays lack permanent lateral stability — temporary bracing must be installed and verified before upper lifts.',
        },
        {
          title: 'Continuous fire egress & yard caps',
          text: 'Protected pedestrian egress routes and tight on-site steel laydown capacity cannot be breached on any shift.',
        },
      ],
      ripple: ['11 specs & crane tables', '294-activity 4D graph', 'Shoring & egress bounds', '4× .csv + 55KB .json + .md'],
      inputTags: ['11 site specs & briefs', 'Crane load-radius tables', 'Live occupancy & egress rules'],
      outputTags: [
        '4× .csv 4D & stability schedules',
        '1× .json temporary-works model',
        '1× .md method statement',
      ],
      scoreLine: 'Py 0.216 (147t, $0.41) → AILANG 0.293 (136t, $0.46)',
      arms: [
        {
          id: 'python',
          label: 'Python',
          runId: 'af4656',
          reward: 0.2159,
          steps: 147,
          tokensM: 4.6,
          listCostUsd: 0.41,
          worldCalls: 377,
          z3Contracts: 0,
        },
        {
          id: 'ailang',
          label: 'AILANG',
          runId: 'e08121',
          reward: 0.2933,
          steps: 136,
          tokensM: 5.25,
          listCostUsd: 0.46,
          worldCalls: 454,
          z3Contracts: 16,
          badge: '+35.8% vs Python · 16 contracts proved',
        },
      ],
    },
    {
      id: 'heat-rejection-life-cycle-cost',
      shortLabel: 'Mechanical',
      shortSystem: '3 cooling-tower plants',
      discipline: 'Mechanical & MEP engineering',
      task: 'heat-rejection-life-cycle-cost',
      image: '/img/ple-cooling-towers.webp',
      imageAlt:
        'Cutaway architectural study of three induced-draft cooling towers on structural steel rooftop dunnage with condenser-water piping headers, heat-exchanger coils, and chiller pumps.',
      imageCaption:
        'Three induced-draft cooling towers on rooftop steel dunnage with condenser-water headers, heat-exchanger coils, and dual pumps.',
      liftPct: '+50.0%',
      pythonReward: 0.1143,
      ailangReward: 0.1714,
      z3Proved: 18,
      publishedNote: 'Matches published GLM 5.2 Mechanical dev score on claude-code (0.175 @ $19.17, 110m) for $0.73',
      brief:
        'Optimize cooling-tower upgrades across 3 campus plants for peak wet-bulb limits, makeup water budgets, and 20-year life-cycle cost.',
      realWorldHeadline: 'What optimizing 3 campus cooling-tower plants actually involves',
      realWorldSub:
        'Evaporative cooling towers reject building heat to outside air — coupling humid summer weather, water chemistry, roof steel weight, and 20-year utility bills.',
      couplings: [
        {
          title: '26,280 hourly weather & load states',
          text: '3 plants (Central, Annex, Lab) × 8,760 hrs/yr from 12,000-row airport weather CSVs and EnergyPlus .idf building simulations.',
          accent: true,
        },
        {
          title: 'Psychrometric wet-bulb ceiling',
          text: 'Leaving water cannot cool below ambient wet-bulb; on peak humid afternoons, undersized towers trip chillers offline.',
        },
        {
          title: 'Roof steel, electrical & water coupling',
          text: 'Larger towers save fan kW but add operating weight on roof framing (S-401.dxf), feeder amps (E-501.dxf), and blowdown water.',
        },
        {
          title: '49-file folder with superseded CAD',
          text: 'Must discard superseded RevB mechanical plans in favor of RevC and keep 8 output workbooks & CAD schedules within 0.4%.',
        },
      ],
      ripple: ['12k-row weather + .idf', 'Psychrometric & water balance', 'Roof & feeder CAD limits', '3× .xlsx + 3× .dxf + .csv + .md'],
      inputTags: ['5 weather .csv (12k+ rows)', 'EnergyPlus .idf models', '4 plant .dxf', '13 PDFs + 10 .docx'],
      outputTags: [
        '3× .xlsx plant LCC workbooks',
        '3× .dxf plant CAD drawings',
        '1× .csv constraint register',
        '1× .md design basis memo',
      ],
      scoreLine: 'Py 0.114 (116t, $0.47) → AILANG 0.171 (127t, $0.73)',
      arms: [
        {
          id: 'python',
          label: 'Python',
          runId: '703cf0',
          reward: 0.1143,
          steps: 116,
          tokensM: 5.55,
          listCostUsd: 0.47,
          worldCalls: 187,
          z3Contracts: 0,
        },
        {
          id: 'ailang',
          label: 'AILANG',
          runId: '0177f4',
          reward: 0.1714,
          steps: 127,
          tokensM: 8.62,
          listCostUsd: 0.73,
          worldCalls: 244,
          z3Contracts: 18,
          badge: '+50.0% vs Python · 18 contracts proved',
        },
      ],
    },
  ],
  costProjections: [
    {
      id: 'mean',
      label: '3-task average',
      tokens: '177 turns · 8.6M tokens/run',
      costs: [
        { model: 'GLM 5.3 Flash (measured run)', note: '1-hour cap · 0.214 mean score across 3 disciplines', usd: 0.74, highlight: true },
        { model: 'Gemini 4 Hydrogen', note: 'Projected token cost on fast frontier tier', usd: 6.46 },
        { model: 'Claude Sonnet 5.5', note: 'Projected token cost on mid-tier coding frontier', usd: 9.28 },
        { model: 'Gemini 4 Neon', note: 'Projected token cost on flagship tier', usd: 12.92, highlight: true },
        { model: 'Claude Opus 5.5 / Gemini 4 Carbon', note: 'Compare published Opus 5.5 dev avg $17.30/task', usd: 17.23 },
      ],
    },
    {
      id: 'seismic-diaphragm-shear',
      label: 'Structural',
      tokens: '269 turns · 12.0M tokens (5 deliverables)',
      costs: [
        { model: 'GLM 5.3 Flash (measured run)', note: '14 proved contracts · 0.1765 blind score', usd: 1.02, highlight: true },
        { model: 'Gemini 4 Hydrogen', note: 'Projected token cost', usd: 8.75 },
        { model: 'Claude Sonnet 5.5', note: 'Projected token cost', usd: 12.61 },
        { model: 'Gemini 4 Neon', note: 'Projected token cost', usd: 17.5, highlight: true },
        { model: 'Claude Opus 5.5 / Gemini 4 Carbon', note: 'Projected token cost', usd: 23.34 },
      ],
    },
    {
      id: 'frame-extension-method',
      label: 'Civil',
      tokens: '136 turns · 5.2M tokens (6 deliverables)',
      costs: [
        { model: 'GLM 5.3 Flash (measured run)', note: '16 proved contracts · 0.2933 blind score', usd: 0.46, highlight: true },
        { model: 'Gemini 4 Hydrogen', note: 'Projected token cost', usd: 4.64 },
        { model: 'Claude Sonnet 5.5', note: 'Projected token cost', usd: 6.56 },
        { model: 'Gemini 4 Neon', note: 'Projected token cost', usd: 9.27, highlight: true },
        { model: 'Claude Opus 5.5 / Gemini 4 Carbon', note: 'Projected token cost', usd: 12.36 },
      ],
    },
    {
      id: 'heat-rejection-life-cycle-cost',
      label: 'Mechanical',
      tokens: '127 turns · 8.6M tokens (8 deliverables)',
      costs: [
        { model: 'GLM 5.3 Flash (measured run)', note: '18 proved contracts · 0.1714 blind score', usd: 0.73, highlight: true },
        { model: 'Gemini 4 Hydrogen', note: 'Projected token cost', usd: 5.99 },
        { model: 'Claude Sonnet 5.5', note: 'Projected token cost', usd: 8.68 },
        { model: 'Gemini 4 Neon', note: 'Projected token cost', usd: 11.99, highlight: true },
        { model: 'Claude Opus 5.5 / Gemini 4 Carbon', note: 'Projected token cost', usd: 15.99 },
      ],
    },
  ],
};

export const PLE_DEEPSEEK = {
  model: 'DeepSeek-V4.1-Flash (same model across all 9 harnesses)',
  summary: {
    ailangMean3: 0.229076,
    cli7Mean3: 0.091857,
    dshMean3: 0.130667,
    bestCliMean3: 0.189667,
    vsCli7Ratio: '2.49×',
    vsDshLiftPct: '+75.3%',
    vsBestCliLiftPct: '+20.8%',
    totalZ3Contracts: 114,
    totalWorldActions: 1486,
    avgTurns: 340,
    avgTokenCostUsd: 0.68,
    avgCacheHitPct: 93,
    wallCapMin: 90,
  },
  runs: [
    {
      id: 'seismic-diaphragm-shear',
      shortLabel: 'Structural',
      task: 'seismic-diaphragm-shear',
      image: '/img/ple-seismic-diaphragm.webp',
      imageAlt: 'Structural seismic roof diaphragm chords and collector drag struts around an interior opening.',
      runId: '95784c',
      reward: 0.181513,
      peakReward: 0.193277,
      cli7Avg: 0.0361,
      dshScore: 0.021,
      bestCliScore: 0.123,
      bestCliName: 'opencode',
      vsCliRatio: '5.04×',
      vsBestCliPct: '+47.6%',
      z3Contracts: 32,
      steps: 329,
      cachedPct: 93,
      tokenCostUsd: 0.7,
      wallMin: 105,
      note: '4 of 7 published CLIs (claude-code, agy, codex, hermes) score 0.000; beats #1 opencode (0.123) by +47.6%',
    },
    {
      id: 'frame-extension-method',
      shortLabel: 'Civil',
      task: 'frame-extension-method',
      image: '/img/ple-crane-extension.webp',
      imageAlt: 'Phased multi-story steel frame extension beside an occupied building with tower crane and shoring.',
      runId: '3a69ee',
      reward: 0.32,
      peakReward: 0.32,
      cli7Avg: 0.1814,
      dshScore: 0.262,
      bestCliScore: 0.327,
      bestCliName: 'opencode',
      vsCliRatio: '1.77×',
      vsBestCliPct: '+22.1% vs dsh',
      z3Contracts: 47,
      steps: 296,
      cachedPct: 94,
      tokenCostUsd: 0.49,
      wallMin: 99,
      note: '47 contracts proved on attempt 1; beats 6 of 7 CLIs + native dsh (0.262), matching 6-hr ceiling (0.327) in 99m',
    },
    {
      id: 'heat-rejection-life-cycle-cost',
      shortLabel: 'Mechanical',
      task: 'heat-rejection-life-cycle-cost',
      image: '/img/ple-cooling-towers.webp',
      imageAlt: 'Three induced-draft cooling towers on structural rooftop dunnage with condenser-water headers.',
      runId: 'd59ea3',
      reward: 0.185714,
      peakReward: 0.185714,
      cli7Avg: 0.0721,
      dshScore: 0.109,
      bestCliScore: 0.178,
      bestCliName: 'pi',
      vsCliRatio: '2.58×',
      vsBestCliPct: '+4.3% vs #1 pi',
      z3Contracts: 35,
      steps: 396,
      cachedPct: 94,
      tokenCostUsd: 0.84,
      wallMin: 100,
      note: '35 contracts proved; beats all 7 published CLIs (incl. #1 pi 0.178 & opencode 0.119) plus native dsh (0.109, +70.4%)',
    },
  ],
  harnesses: [
    {
      id: 'ailang-world',
      label: 'AILANG + Parse + World (ours)',
      sub: '90-min cap · 114 proved contracts · 93% prompt cache (3-task Co-Authored sweep)',
      kind: 'ours',
      structural: 0.181513,
      civil: 0.32,
      mechanical: 0.185714,
      mean3: 0.229076,
      overall29: null,
      costUsd: 0.68,
      wallMin: 101,
    },
    {
      id: 'opencode',
      label: 'opencode (#1 published CLI)',
      sub: 'Published dev leaderboard · 6-hr cap (29-task overall 0.221)',
      kind: 'cli',
      structural: 0.123,
      civil: 0.327,
      mechanical: 0.119,
      mean3: 0.189667,
      overall29: 0.221,
      costUsd: 3.0,
      wallMin: 172,
    },
    {
      id: 'pi',
      label: 'pi (#2 published CLI)',
      sub: 'Published dev leaderboard · 6-hr cap (29-task overall 0.203)',
      kind: 'cli',
      structural: 0.114,
      civil: 0.263,
      mechanical: 0.178,
      mean3: 0.185,
      overall29: 0.203,
      costUsd: 4.07,
      wallMin: 160,
    },
    {
      id: 'dsh',
      label: 'dsh (DeepSeek native harness)',
      sub: 'Vendor-native reference harness · 6-hr cap (29-task overall 0.170)',
      kind: 'native',
      structural: 0.021,
      civil: 0.262,
      mechanical: 0.109,
      mean3: 0.130667,
      overall29: 0.17,
      costUsd: 5.12,
      wallMin: 243,
    },
    {
      id: 'claude-code',
      label: 'claude-code',
      sub: 'Published dev leaderboard · 6-hr cap (29-task overall 0.128)',
      kind: 'cli',
      structural: 0.0,
      civil: 0.198,
      mechanical: 0.086,
      mean3: 0.094667,
      overall29: 0.128,
      costUsd: 3.71,
      wallMin: 231,
    },
    {
      id: 'agy',
      label: 'agy',
      sub: 'Published dev leaderboard · 6-hr cap (29-task overall 0.080)',
      kind: 'cli',
      structural: 0.0,
      civil: 0.129,
      mechanical: 0.063,
      mean3: 0.064,
      overall29: 0.08,
      costUsd: 3.5,
      wallMin: 228,
    },
    {
      id: 'codex',
      label: 'codex',
      sub: 'Published dev leaderboard · 6-hr cap (29-task overall 0.059)',
      kind: 'cli',
      structural: 0.0,
      civil: 0.074,
      mechanical: 0.043,
      mean3: 0.039,
      overall29: 0.059,
      costUsd: 2.1,
      wallMin: 314,
    },
    {
      id: 'hermes',
      label: 'hermes',
      sub: 'Published dev leaderboard · 6-hr cap (29-task overall 0.047)',
      kind: 'cli',
      structural: 0.0,
      civil: 0.101,
      mechanical: 0.007,
      mean3: 0.036,
      overall29: 0.047,
      costUsd: 2.71,
      wallMin: 230,
    },
    {
      id: 'openhands',
      label: 'openhands',
      sub: 'Published dev leaderboard · 6-hr cap (29-task overall 0.050)',
      kind: 'cli',
      structural: 0.016,
      civil: 0.079,
      mechanical: 0.009,
      mean3: 0.034667,
      overall29: 0.05,
      costUsd: 2.0,
      wallMin: 201,
    },
  ],
};

const barClass = id => (id === 'python' ? styles.barPython : styles.barZ3);

export function PleSameModelComparison() {
  const [metric, setMetric] = useState('mean3');
  const tabs = [
    { id: 'mean3', label: '3-discipline mean (2.49× CLI avg)', max: 0.25 },
    { id: 'structural', label: 'Structural (5.04×)', max: 0.22 },
    { id: 'civil', label: 'Civil (1.77×)', max: 0.36 },
    { id: 'mechanical', label: 'Mechanical (2.58×)', max: 0.22 },
  ];
  const activeTab = tabs.find(t => t.id === metric) || tabs[0];
  const sorted = [...PLE_DEEPSEEK.harnesses].sort((a, b) => b[metric] - a[metric]);

  return (
    <div className={styles.showcase}>
      <div className={`${styles.panel} ${styles.panelAccent}`} role="region" aria-label="Same-model DeepSeek-V4.1-Flash harness comparison">
        <div className={styles.panelHeader}>
          <div>
            <div className={styles.panelTitle}>
              Like-for-like on DeepSeek-V4.1-Flash: higher score, 4.4× cheaper, and 2.2× quicker
            </div>
            <p className={styles.panelSub}>
              Identical foundation model (<code>DeepSeek-V4.1-Flash</code>) across all 9 harnesses · each row shows blind
              engineering score, API token cost, and actual runtime per task
            </p>
          </div>
          <div className={styles.filterBar} role="tablist" aria-label="Select discipline for DeepSeek-V4.1-Flash comparison">
            {tabs.map(t => (
              <button
                key={t.id}
                type="button"
                role="tab"
                aria-selected={metric === t.id}
                onClick={() => setMetric(t.id)}
                className={`${styles.filterBtn} ${metric === t.id ? styles.filterBtnActive : ''}`}
              >
                {t.label}
              </button>
            ))}
          </div>
        </div>

        <div className={styles.costRows}>
          {sorted.map(row => {
            const val = row[metric];
            const pct = val <= 0 ? 0 : Math.max(2.5, Math.min(100, (val / activeTab.max) * 100));
            const isOurs = row.kind === 'ours';
            const fillClass = isOurs
              ? `${styles.costFill} ${styles.costFillHighlight}`
              : row.kind === 'native'
              ? styles.costFill
              : styles.costFillMuted;
            return (
              <div key={row.id} className={`${styles.lbRow} ${isOurs ? styles.lbRowOurs : ''}`}>
                <div className={styles.costModel}>
                  {row.label}
                  <small>{row.sub}</small>
                </div>
                <div className={styles.costTrack}>
                  {pct > 0 && <div className={fillClass} style={{ width: `${pct}%` }} />}
                </div>
                <div className={styles.lbMeta}>
                  {val.toFixed(3)} · ${row.costUsd.toFixed(2)} · {row.wallMin}m
                </div>
              </div>
            );
          })}
        </div>

        <div className={styles.plotMiniGrid} aria-label="Per-discipline DeepSeek-V4.1-Flash AILANG results">
          {PLE_DEEPSEEK.runs.map(r => {
            const tabKey =
              r.shortLabel === 'Structural'
                ? 'structural'
                : r.shortLabel === 'Civil'
                ? 'civil'
                : 'mechanical';
            const isActive = metric === tabKey;
            return (
              <button
                key={r.id}
                type="button"
                onClick={() => setMetric(isActive ? 'mean3' : tabKey)}
                className={`${styles.plotMiniCard} ${styles.plotMiniCardBtn} ${
                  isActive ? styles.plotMiniCardActive : ''
                }`}
              >
                <div className={styles.plotMiniThumbWrap}>
                  <img
                    src={r.image}
                    width="1248"
                    height="832"
                    alt={r.imageAlt}
                    className={styles.plotMiniThumb}
                    loading="lazy"
                  />
                </div>
                <div className={styles.plotMiniBody}>
                  <span className={styles.plotMiniTitle}>
                    {r.shortLabel} · {r.vsCliRatio} 7-CLI avg ({r.cli7Avg.toFixed(3)})
                  </span>
                  <span className={styles.plotMiniScore}>
                    AILANG {r.reward.toFixed(3)} ({r.z3Contracts} contracts · ${r.tokenCostUsd.toFixed(2)})
                  </span>
                  <span className={styles.plotMiniSub}>{r.note}</span>
                </div>
              </button>
            );
          })}
        </div>

        <p className={styles.caption}>
          Holding the foundation model fixed on <code>DeepSeek-V4.1-Flash</code>, our AILANG harness averaged{' '}
          <strong>0.229 across Structural, Civil, and Mechanical (114 proved contracts, $0.68/task, ~101 min)</strong> —{' '}
          <strong>2.49× the 7-harness CLI mean (0.092)</strong>, <strong>+75.3% over DeepSeek&apos;s native dsh (0.131)</strong>,
          and <strong>+20.8% over #1 opencode (0.190)</strong> at 4–7× lower token cost. Scope note: our 3 Co-Authored
          package runs (N = 1/task, 90-min cap) vs published 3-run discipline means across PLE-Bench&apos;s 29 dev tasks (6-hr cap).
        </p>
      </div>
    </div>
  );
}

export function PleHero() {
  return (
    <section className={styles.showcase}>
      <div className={styles.heroWrap}>
        <a href="/docs/benchmarks/third-party" className={styles.backLink}>
          ← Back to Third-Party Benchmarks
        </a>

        <div className={styles.heroCard}>
          <div className={styles.heroStage}>
            <img
              src="/img/ailang-study.webp"
              width="1536"
              height="1024"
              alt="Architectural arch and fitted keystone study on white paper illustrating AILANG's structural guarantees."
              className={styles.heroBackdrop}
            />
            <div className={styles.heroWash} aria-hidden="true" />

            <div className={styles.heroCopy}>
              <div className={styles.heroKicker}>
                AILANG · Google Research &amp; Stanford PLE-Bench · Like-for-Like on DeepSeek-V4.1-Flash
              </div>
              <h1 className={styles.heroTitle}>
                2.49× the score, 4.4× cheaper, and 2.2× quicker — like-for-like on the same model
              </h1>
              <p className={styles.heroLead}>
                Holding the foundation model fixed on PLE-Bench leaderboard model <strong>DeepSeek-V4.1-Flash</strong>,
                our verified AILANG harness ranked <strong>#1 across all 9 harnesses</strong> — scoring{' '}
                <strong>0.229 across Structural, Civil, and Mechanical (114 proved contracts)</strong> for{' '}
                <strong>$0.68 in 101 minutes</strong>, versus <code>0.092</code>, <code>$3.01</code>, and{' '}
                <code>219 minutes</code> across the 7 published CLI harnesses (and <code>0.131</code>,{' '}
                <code>$5.12</code>, and <code>243 minutes</code> on DeepSeek&apos;s native <code>dsh</code>).
              </p>

              <div className={styles.siteActions}>
                <a href="#results" className={styles.btnPrimary}>
                  See the like-for-like results
                </a>
                <a href="#how-it-works" className={styles.btnPaperSecondary}>
                  How the stack works
                </a>
                <a href="#get-in-touch" className={styles.btnPaperSecondary}>
                  Talk to Sunholo
                </a>
              </div>

              <div className={styles.metaTags}>
                <span className={styles.metaTag}>Same model · DeepSeek-V4.1-Flash</span>
                <span className={styles.metaTag}>11–49 input files → 5–8 deliverables</span>
                <span className={styles.metaTag}>Blind Cloud Build grading</span>
              </div>
            </div>
          </div>

          <div className={styles.heroStatsBand}>
            <div className={`${styles.heroStat} ${styles.heroStatAccent}`}>
              <strong>2.49× higher score</strong>
              <span>#1 of 9 harnesses on DeepSeek-V4.1-Flash (0.229 vs 0.092 CLI avg · +20.8% vs #1 opencode)</span>
            </div>
            <div className={`${styles.heroStat} ${styles.heroStatAccent}`}>
              <strong>4.4× cheaper ($0.68)</strong>
              <span>vs $3.01 CLI average ($2.00–$4.07) · 7.5× cheaper than DeepSeek native dsh ($5.12)</span>
            </div>
            <div className={styles.heroStat}>
              <strong>2.2× quicker (101 min)</strong>
              <span>vs 219 min CLI average (160–314m) · 2.4× quicker than native dsh (243m)</span>
            </div>
            <div className={styles.heroStat}>
              <strong>+75.3% vs native dsh</strong>
              <span>Won 3 of 3 disciplines over DeepSeek&apos;s vendor harness (114 contracts proved)</span>
            </div>
          </div>
        </div>
      </div>
    </section>
  );
}

export function PleLeaderboardContext() {
  const maxScore = 0.65;
  return (
    <div className={styles.showcase}>
      <div className={styles.panel}>
        <div className={styles.panelHeader}>
          <div>
            <div className={styles.panelTitle}>
              Where a $0.74, 1-hour Flash model in AILANG sits against the published leaderboard
            </div>
            <p className={styles.panelSub}>
              Published public-dev figures from <code>ple-bench.com/leaderboard?set=dev</code> (6-hour cap, 3-run mean
              across 29 dev tasks) vs our 3-discipline paired pilot (1-hour cap, 1 run/cell)
            </p>
          </div>
        </div>

        <div className={styles.costRows}>
          {PLE_PILOT.publishedBenchmarks.map(row => {
            const pct = Math.max(2, Math.min(100, (row.score / maxScore) * 100));
            const isOurs = row.kind === 'ours';
            const fillClass = isOurs
              ? `${styles.costFill} ${styles.costFillHighlight}`
              : row.kind === 'slate'
              ? styles.costFill
              : styles.costFillMuted;
            return (
              <div key={row.label} className={`${styles.lbRow} ${isOurs ? styles.lbRowOurs : ''}`}>
                <div className={styles.costModel}>
                  {row.label}
                  <small>{row.sub}</small>
                </div>
                <div className={styles.costTrack}>
                  <div className={fillClass} style={{ width: `${pct}%` }} />
                </div>
                <div className={styles.lbMeta}>
                  {row.displayScore} · {row.meta}
                </div>
              </div>
            );
          })}
        </div>

        <div className={styles.plotMiniGrid} aria-label="Per-discipline comparison against published leaderboard scores">
          {PLE_PILOT.disciplines.map(d => {
            const ail = d.arms.find(a => a.id === 'ailang');
            return (
              <div key={d.id} className={styles.plotMiniCard}>
                <div className={styles.plotMiniThumbWrap}>
                  <img
                    src={d.image}
                    width="1248"
                    height="832"
                    alt={d.imageAlt}
                    className={styles.plotMiniThumb}
                    loading="lazy"
                  />
                </div>
                <div className={styles.plotMiniBody}>
                  <span className={styles.plotMiniTitle}>{d.shortLabel} · {d.task}</span>
                  <span className={styles.plotMiniScore}>
                    AILANG {d.ailangReward.toFixed(3)} (${ail.listCostUsd.toFixed(2)} · 1h)
                  </span>
                  <span className={styles.plotMiniSub}>{d.publishedNote}</span>
                </div>
              </div>
            );
          })}
        </div>

        <p className={styles.caption}>
          On standard CLI harnesses, open models under $1/task stall below <code>0.055</code> because ad-hoc scripts
          burn turns on raw CAD/CSV parsing and hit PLE-Bench&apos;s hard-constraint cliff. Pairing a lightweight Flash
          model with deterministic parsing and AILANG contract verification reached <strong>0.214 for $0.74 in 1 hour</strong> —
          ahead of Gemini 3.1 Pro (<code>0.135</code> at $2.70–$4.61) and alongside full GLM 5.2 (
          <code>0.213–0.252</code> at $12.71–$19.17 and ~2 hours/task).
        </p>
      </div>
    </div>
  );
}

export function PleArchitectureDiagram() {
  return (
    <div className={styles.showcase}>
      <div className={`${styles.panel} ${styles.panelAccent}`} role="region" aria-label="AILANG Long-Horizon Engineering Architecture Diagram">
        <div className={styles.panelTitle}>
          How AILANG Parse, the AILANG harness, and AILANG World work together
        </div>
        <p className={styles.panelSub}>
          The harness itself is written in AILANG (24 modules with verified policy contracts), coordinating document
          extraction, formal contract verification, and sandboxed file generation.
        </p>

        <div className={styles.archFlow}>
          <div className={styles.archCol}>
            <div>
              <div className={styles.archRole}>Inputs in</div>
              <div className={styles.archColTitle}>Project folder</div>
              <div className={styles.chipStack}>
                <div className={styles.fileChip}>PDF codes &amp; memos</div>
                <div className={styles.fileChip}>AutoCAD .dxf &amp; BIM .ifc</div>
                <div className={styles.fileChip}>EnergyPlus .idf models</div>
                <div className={styles.fileChip}>12k-row .csv &amp; .xlsx</div>
              </div>
            </div>
            <div className={styles.archFoot}>11–49 raw files (incl. outdated drafts)</div>
          </div>

          <div className={styles.archArrow} aria-hidden="true">→</div>

          <div className={styles.worldFrame}>
            <div className={styles.worldTop}>
              <span className={styles.worldTitle}>
                <i className={styles.worldDot} aria-hidden="true" />
                AILANG World · Sandboxed worktree &amp; audit trail
              </span>
              <span className={styles.worldMeta}>1,486 tool calls logged · 114 proved contracts · zero manual tampering</span>
            </div>

            <div className={styles.innerStack}>
              <div className={styles.parseBox}>
                <div>
                  <div className={styles.boxTagParse}>1 · Document &amp; CAD ingestion</div>
                  <div className={styles.subBoxTitle}>AILANG Parse</div>
                  <p className={styles.subBoxText}>
                    Extracts 31 engineering formats into structured tables and searchable clauses up front.
                  </p>
                </div>
                <div className={styles.parseCallout}>100 → 16 reading turns</div>
              </div>

              <div className={styles.archArrow} aria-hidden="true">→</div>

              <div className={styles.harnessBox}>
                <div>
                  <div className={styles.boxTagAilang}>2 · Verified agent core</div>
                  <div className={styles.subBoxTitle}>Harness written in AILANG</div>
                  <p className={styles.subBoxText}>
                    Locks ad-hoc scripting during design so one verified model drives every output file:
                  </p>
                </div>

                <div className={styles.stageRow}>
                  <div className={styles.stageStep}>
                    <strong>1. Filter rules</strong>
                    <span>Keep adopted codes; reject superseded drafts</span>
                  </div>

                  <div className={`${styles.stageStep} ${styles.stageStepHighlight}`}>
                    <strong>2. Prove contracts</strong>
                    <span>1 typed AILANG model proved for all inputs</span>
                  </div>

                  <div className={styles.stageStep}>
                    <strong>3. Render files</strong>
                    <span>Emit all deliverables from 1 verified JSON</span>
                  </div>
                </div>
              </div>
            </div>

            <div className={styles.mcpRow}>
              <span>Audited World MCP boundary:</span>
              <div className={styles.mcpCodes}>
                <span className={styles.mcpCode}>ailang-check</span>
                <span className={styles.mcpCode}>ailang-verify</span>
                <span className={styles.mcpCode}>ailang-read / write</span>
                <span className={styles.mcpCode}>workspace-exec</span>
              </div>
            </div>
          </div>

          <div className={styles.archArrow} aria-hidden="true">→</div>

          <div className={`${styles.archCol} ${styles.archColOut}`}>
            <div>
              <div className={styles.archRole}>Package out</div>
              <div className={styles.archColTitle}>submission.zip</div>
              <div className={styles.chipStack}>
                <div className={styles.fileChip}>Excel calc books (.xlsx)</div>
                <div className={styles.fileChip}>AutoCAD drawings (.dxf)</div>
                <div className={styles.fileChip}>Schedules &amp; models (.csv/.json)</div>
                <div className={styles.fileChip}>Engineering reports (.md)</div>
              </div>
            </div>
            <div className={styles.archFoot}>5–8 coordinated files (2.49× published CLIs)</div>
          </div>
        </div>
      </div>
    </div>
  );
}

export function PleWhyDiagram() {
  return (
    <div className={styles.showcase}>
      <div className={styles.lanesWrap}>
        <div className={styles.lane}>
          <div className={styles.laneHead}>
            <span className={styles.laneTitle}>Standard CLI harnesses — why they cost more &amp; stall</span>
            <span className={styles.laneScore}>0.092 avg · $3.01/task · 219 min</span>
          </div>
          <div className={styles.laneSteps}>
            <div className={styles.laneStep}>
              <strong>1. Ad-hoc file scripts</strong>
              Spends hours &amp; millions of tokens writing custom readers for .dxf, .idf &amp; 12k-row CSVs
            </div>
            <div className={styles.laneStep}>
              <strong>2. Single-point checks</strong>
              Tests one sample value; misses peak load or summer wet-bulb hours
            </div>
            <div className={styles.laneStep}>
              <strong>3. Cross-file drift</strong>
              Spreadsheet tabs, CAD callouts &amp; report numbers drift apart
            </div>
            <div className={styles.laneStep}>
              <strong>4. Hard-constraint cliff</strong>
              One missed code limit zeroes out PLE-Bench&apos;s 60% optimization bonus
            </div>
          </div>
        </div>

        <div className={`${styles.lane} ${styles.laneOrange}`}>
          <div className={styles.laneHead}>
            <span className={styles.laneTitle}>AILANG harness — higher score, cheaper, quicker</span>
            <span className={styles.laneScore}>0.229 avg · $0.68/task (4.4× cheaper) · 101 min (2.2× quicker)</span>
          </div>
          <div className={styles.laneSteps}>
            <div className={styles.laneStep}>
              <strong>1. Deterministic parse</strong>
              AILANG Parse extracts 31 formats up front without throwaway scripts
            </div>
            <div className={styles.laneStep}>
              <strong>2. Proved contracts</strong>
              Verifies physics &amp; code bounds across all valid inputs (114 contracts)
            </div>
            <div className={styles.laneStep}>
              <strong>3. One model → all files</strong>
              Every .xlsx, .dxf, .csv &amp; .md renders from the same verified JSON
            </div>
            <div className={`${styles.laneStep} ${styles.laneStepWin}`}>
              <strong>4. #1 across all 9 harnesses</strong>
              Structural 5.04× · Civil 1.77× · Mechanical 2.58× (+75.3% vs native dsh)
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}

export function PleRealWorldAnatomy() {
  const [selectedId, setSelectedId] = useState('heat-rejection-life-cycle-cost');
  const active =
    PLE_PILOT.disciplines.find(d => d.id === selectedId) || PLE_PILOT.disciplines[2];

  return (
    <div className={styles.showcase}>
      <div className={`${styles.panel} ${styles.panelAccent}`}>
        <div>
          <div className={styles.panelTitle}>
            Inside an engineering task: coupled physics, CAD plans, and conflicting revisions
          </div>
          <p className={styles.panelSub}>
            Click any of the 3 engineering tasks below to inspect the physical system and constraints behind its brief
          </p>
        </div>

        <div className={styles.anatomyTabStrip} role="tablist" aria-label="Select engineering task anatomy">
          {[PLE_PILOT.disciplines[2], PLE_PILOT.disciplines[0], PLE_PILOT.disciplines[1]].map(d => {
            const isSelected = selectedId === d.id;
            const dsRun = PLE_DEEPSEEK.runs.find(r => r.id === d.id);
            return (
              <button
                key={d.id}
                type="button"
                role="tab"
                aria-selected={isSelected}
                onClick={() => setSelectedId(d.id)}
                className={`${styles.anatomyTab} ${isSelected ? styles.anatomyTabActive : ''}`}
              >
                <img
                  src={d.image}
                  width="1248"
                  height="832"
                  alt=""
                  aria-hidden="true"
                  className={styles.anatomyTabThumb}
                  loading="lazy"
                />
                <span className={styles.anatomyTabText}>
                  <span className={styles.anatomyTabLabel}>{d.shortSystem}</span>
                  <span className={styles.anatomyTabMeta}>
                    {d.shortLabel} · {dsRun ? `${dsRun.vsCliRatio} CLI avg` : d.liftPct}
                  </span>
                </span>
                <span className={styles.anatomyTabState}>{isSelected ? 'Selected' : 'View →'}</span>
              </button>
            );
          })}
        </div>

        <div className={styles.anatomyGrid}>
          <figure className={styles.anatomyArtWrap}>
            <img
              src={active.image}
              width="1248"
              height="832"
              alt={active.imageAlt}
              className={styles.anatomyImg}
              loading="lazy"
            />
            <figcaption className={styles.anatomyArtCap}>{active.imageCaption}</figcaption>
          </figure>

          <div>
            <h3 className={styles.anatomyHeadline}>{active.realWorldHeadline}</h3>
            <p className={styles.anatomyQuote}>{active.realWorldSub}</p>

            <div className={styles.couplingGrid}>
              {active.couplings.map(c => (
                <div
                  key={c.title}
                  className={`${styles.couplingBox} ${c.accent ? styles.couplingBoxAccent : ''}`}
                >
                  <div className={styles.couplingTitle}>{c.title}</div>
                  <p className={styles.couplingText}>{c.text}</p>
                </div>
              ))}
            </div>

            <div className={styles.rippleBar}>
              <span className={styles.rippleLabel}>Coupled chain:</span>
              {active.ripple.map((step, idx) => (
                <React.Fragment key={step}>
                  {idx > 0 && <span className={styles.rippleArrow}>→</span>}
                  <span className={styles.rippleStep}>{step}</span>
                </React.Fragment>
              ))}
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}

export function PleProjectPackages() {
  return (
    <div className={styles.showcase}>
      <div className={styles.taskGrid}>
        {PLE_PILOT.disciplines.map(d => {
          const dsRun = PLE_DEEPSEEK.runs.find(r => r.id === d.id);
          return (
            <div key={d.id} className={styles.taskCard}>
              <div>
                <div className={styles.taskThumbWrap}>
                  <img
                    src={d.image}
                    width="1248"
                    height="832"
                    alt={d.imageAlt}
                    className={styles.taskThumb}
                    loading="lazy"
                  />
                </div>
                <div className={styles.taskTop}>
                  <span className={styles.taskDisc}>{d.discipline}</span>
                  <span className={styles.taskDelta}>{dsRun ? `${dsRun.vsCliRatio} CLI avg` : d.liftPct}</span>
                </div>
                <h3 className={styles.taskName}>{d.task}</h3>
                <p className={styles.taskBrief}>{d.brief}</p>

                <div className={styles.ioBlock}>
                  <div className={styles.ioHeading}>Inputs provided</div>
                  <div className={styles.tagList}>
                    {d.inputTags.map(t => (
                      <span key={t} className={styles.tagItem}>
                        {t}
                      </span>
                    ))}
                  </div>
                </div>

                <div className={styles.ioBlock}>
                  <div className={styles.ioHeading}>Deliverables produced (submission.zip)</div>
                  <div className={styles.tagList}>
                    {d.outputTags.map(t => (
                      <span key={t} className={`${styles.tagItem} ${styles.tagItemOut}`}>
                        {t}
                      </span>
                    ))}
                  </div>
                </div>
              </div>

              <div>
                <div className={styles.taskFoot}>
                  <span>
                    {dsRun
                      ? `AILANG ${dsRun.reward.toFixed(3)} ($${dsRun.tokenCostUsd.toFixed(2)}) vs ${dsRun.cli7Avg.toFixed(3)} CLI avg`
                      : d.scoreLine}
                  </span>
                  <strong>{dsRun ? dsRun.z3Contracts : d.z3Proved} contracts</strong>
                </div>
                <div className={styles.archFoot}>{dsRun ? dsRun.note : d.publishedNote}</div>
              </div>
            </div>
          );
        })}
      </div>
    </div>
  );
}

export function PleCostProjector() {
  const [selectedId, setSelectedId] = useState('mean');
  const active =
    PLE_PILOT.costProjections.find(c => c.id === selectedId) || PLE_PILOT.costProjections[0];
  const maxUsd = 24;

  return (
    <div className={styles.showcase}>
      <div className={styles.panel}>
        <div className={styles.panelHeader}>
          <div>
            <div className={styles.panelTitle}>Token cost per 1-hour package across models</div>
            <p className={styles.panelSub}>
              Measured workload: <strong>{active.tokens}</strong>
            </p>
          </div>
          <div className={styles.filterBar} role="tablist" aria-label="Select task for cost projection">
            {PLE_PILOT.costProjections.map(item => (
              <button
                key={item.id}
                type="button"
                role="tab"
                aria-selected={selectedId === item.id}
                onClick={() => setSelectedId(item.id)}
                className={`${styles.filterBtn} ${selectedId === item.id ? styles.filterBtnActive : ''}`}
              >
                {item.label}
              </button>
            ))}
          </div>
        </div>

        <div className={styles.plotMiniGrid} aria-label="Select task package by engineering diagram">
          {PLE_PILOT.disciplines.map(d => {
            const ail = d.arms.find(a => a.id === 'ailang');
            const isActive = selectedId === d.id;
            return (
              <button
                key={d.id}
                type="button"
                onClick={() => setSelectedId(isActive ? 'mean' : d.id)}
                className={`${styles.plotMiniCard} ${styles.plotMiniCardBtn} ${
                  isActive ? styles.plotMiniCardActive : ''
                }`}
              >
                <div className={styles.plotMiniThumbWrap}>
                  <img
                    src={d.image}
                    width="1248"
                    height="832"
                    alt={d.imageAlt}
                    className={styles.plotMiniThumb}
                    loading="lazy"
                  />
                </div>
                <div className={styles.plotMiniBody}>
                  <span className={styles.plotMiniTitle}>{d.shortLabel} package</span>
                  <span className={styles.plotMiniScore}>
                    ${ail.listCostUsd.toFixed(2)} measured ({ail.steps} turns)
                  </span>
                  <span className={styles.plotMiniSub}>{ail.tokensM.toFixed(1)}M tok · {d.outputTags.length} output specs</span>
                </div>
              </button>
            );
          })}
        </div>

        <div className={styles.costRows}>
          {active.costs.map(row => {
            const pct = Math.max(3, Math.min(100, (row.usd / maxUsd) * 100));
            return (
              <div key={row.model} className={styles.costRow}>
                <div className={styles.costModel}>
                  {row.model}
                  <small>{row.note}</small>
                </div>
                <div className={styles.costTrack}>
                  <div
                    className={`${styles.costFill} ${row.highlight ? styles.costFillHighlight : ''}`}
                    style={{ width: `${pct}%` }}
                  />
                </div>
                <div className={styles.costVal}>${row.usd.toFixed(2)}</div>
              </div>
            );
          })}
        </div>
      </div>
    </div>
  );
}

export function PleContactCta() {
  return (
    <div className={styles.showcase} id="get-in-touch">
      <div className={styles.slateBand}>
        <h3 className={styles.slateTitle}>
          Evaluate AILANG on your own multi-document workflows
        </h3>
        <p className={styles.slateBody}>
          This page summarises the headline architecture and 3-discipline benchmark results. Get in touch with Sunholo
          for the per-episode World provenance traces, a walkthrough of the AILANG harness, or a scoped pilot on your
          engineering, audit, or compliance deliverables.
        </p>
        <div className={styles.siteActions}>
          <a
            href="https://www.sunholo.com/index.html#contact"
            target="_blank"
            rel="noopener noreferrer"
            className={styles.btnPrimary}
          >
            Get in touch with Sunholo
          </a>
          <a
            href="https://www.sunholo.com/ailang-parse/"
            target="_blank"
            rel="noopener noreferrer"
            className={styles.btnSlateGhost}
          >
            Try AILANG Parse demos
          </a>
          <a
            href="https://github.com/sunholo-data/ailang"
            target="_blank"
            rel="noopener noreferrer"
            className={styles.btnSlateGhost}
          >
            AILANG on GitHub
          </a>
        </div>
      </div>
    </div>
  );
}

function PleDisciplineChart({ filterId = 'all', onSelectFilter, clipPrefix = 'ple-plot' }) {
  const shown =
    filterId === 'all'
      ? PLE_PILOT.disciplines
      : PLE_PILOT.disciplines.filter(d => d.id === filterId);

  const thumbW = 120;
  const thumbH = 80;
  const textX = 136;
  const L = 198;
  const R = 248;
  const T = 10;
  const B = 30;
  const W = 860;
  const maxVal = 0.35;
  const pw = W - L - R;
  const x = v => L + (Math.min(v, maxVal) / maxVal) * pw;
  const barH = 22;
  const armGap = 8;
  const groupHeader = 26;
  const groupGap = 24;

  let curY = T;
  const groups = shown.map(d => {
    const gy = curY;
    const barsTop = gy + groupHeader;
    const barsHeight = d.arms.length * barH + (d.arms.length - 1) * armGap;
    const gh = Math.max(thumbH, groupHeader + barsHeight);
    curY += gh + groupGap;
    return { ...d, gy, barsTop, barsBottom: barsTop + barsHeight, gh };
  });
  const H = curY - groupGap + B;
  const ticks = [0, 0.05, 0.1, 0.15, 0.2, 0.25, 0.3, 0.35];
  const singleFocus = shown.length === 1 ? shown[0] : null;

  return (
    <figure className={`${styles.panel} ${styles.panelAccent}`}>
      <div className={styles.panelHeader}>
        <div>
          <div className={styles.panelTitle}>
            Head-to-head blind score: AILANG vs Python (same model, 1-hour cap)
          </div>
          <p className={styles.panelSub}>
            Hover any bar for turns, token volume, and API cost · 0–1 blind engineering test score
          </p>
        </div>
        {onSelectFilter && (
          <div className={styles.filterBar} role="tablist" aria-label="Filter engineering discipline">
            <button
              type="button"
              role="tab"
              aria-selected={filterId === 'all'}
              onClick={() => onSelectFilter('all')}
              className={`${styles.filterBtn} ${filterId === 'all' ? styles.filterBtnActive : ''}`}
            >
              All 3 disciplines
            </button>
            {PLE_PILOT.disciplines.map(d => (
              <button
                key={d.id}
                type="button"
                role="tab"
                aria-selected={filterId === d.id}
                onClick={() => onSelectFilter(d.id)}
                className={`${styles.filterBtn} ${filterId === d.id ? styles.filterBtnActive : ''}`}
              >
                {d.shortLabel} ({d.liftPct})
              </button>
            ))}
          </div>
        )}
      </div>

      <div className={styles.legend}>
        <span>
          <i className={`${styles.swatch} ${styles.swZ3}`} />
          AILANG (avg 177 turns · $0.74/run)
        </span>
        <span>
          <i className={`${styles.swatch} ${styles.swPy}`} />
          Python (avg 175 turns · $0.63/run)
        </span>
      </div>

      <svg
        viewBox={`0 0 ${W} ${H}`}
        className={styles.svg}
        role="img"
        aria-label="Grouped horizontal bar chart with architectural task illustrations comparing Python and AILANG across Structural, Civil, and Mechanical PLE-Bench tasks."
      >
        <defs>
          {groups.map(g => (
            <clipPath key={g.id} id={`${clipPrefix}-${g.id}`}>
              <rect x={3} y={g.gy + 3} width={thumbW - 6} height={thumbH - 6} rx={2} />
            </clipPath>
          ))}
        </defs>

        {groups.map(g => (
          <g key={g.id}>
            <g
              className={onSelectFilter ? styles.plotThumbInteractive : undefined}
              onClick={
                onSelectFilter
                  ? () => onSelectFilter(filterId === g.id ? 'all' : g.id)
                  : undefined
              }
            >
              <title>{`${g.discipline} (${g.task}): ${g.brief}`}</title>
              <rect
                x={0}
                y={g.gy}
                width={thumbW}
                height={thumbH}
                rx={3}
                className={styles.plotThumbCard}
              />
              <image
                href={g.image}
                x={3}
                y={g.gy + 3}
                width={thumbW - 6}
                height={thumbH - 6}
                preserveAspectRatio="xMidYMid slice"
                clipPath={`url(#${clipPrefix}-${g.id})`}
              />
            </g>

            <text x={textX} y={g.gy + 15} className={styles.groupTitle}>
              {g.discipline} — {g.task}
            </text>

            {ticks.map(t => (
              <line
                key={t}
                x1={x(t)}
                y1={g.barsTop - 3}
                x2={x(t)}
                y2={g.barsBottom + 3}
                className={t === 0 ? styles.axisLine : styles.gridLine}
              />
            ))}

            {g.arms.map((arm, ai) => {
              const y = g.barsTop + ai * (barH + armGap);
              const barW = Math.max(3, x(arm.reward) - L);
              const isAilang = arm.id === 'ailang';
              return (
                <g key={arm.runId} className={styles.barGroup}>
                  <title>
                    {`${g.discipline} (${g.task}) · ${arm.label} [run ${arm.runId}]: score ${arm.reward.toFixed(
                      4
                    )} | ${arm.steps} turns | ${arm.tokensM.toFixed(2)}M tokens | $${arm.listCostUsd.toFixed(
                      2
                    )} API token cost${arm.z3Contracts ? ` | ${arm.z3Contracts} contracts proved` : ''}`}
                  </title>
                  <rect x={130} y={y - 2} width={W - 130} height={barH + 4} rx={2} className={styles.rowHover} />
                  <text
                    x={L - 10}
                    y={y + 15}
                    textAnchor="end"
                    className={isAilang ? styles.armLabelZ3 : styles.armLabel}
                  >
                    {arm.label}
                  </text>
                  <rect x={L} y={y} width={barW} height={barH} rx={2} className={barClass(arm.id)} />
                  <text x={x(arm.reward) + 8} y={y + 15} className={styles.valLabel}>
                    {arm.reward.toFixed(3)}
                  </text>
                  {arm.badge && (
                    <text x={x(arm.reward) + 50} y={y + 15} className={styles.liftBadge}>
                      {arm.badge}
                    </text>
                  )}
                </g>
              );
            })}
          </g>
        ))}

        {ticks.map(t => (
          <text key={t} x={x(t)} y={H - 8} textAnchor="middle" className={styles.tickText}>
            {t.toFixed(2)}
          </text>
        ))}
      </svg>

      {singleFocus && (
        <div className={styles.plotFocusBanner}>
          <span>{singleFocus.brief}</span>
          <span className={styles.plotFocusNote}>{singleFocus.publishedNote}</span>
        </div>
      )}

      <figcaption className={styles.caption}>
        Same open-weights model (<code>GLM 5.3 Flash</code>), same ~175-turn horizon, and $0.74 average token cost.
        AILANG outperformed Python across Structural (<strong>+34.6%</strong>), Civil (<strong>+35.8%</strong>), and
        Mechanical (<strong>+50.0%</strong>) engineering deliverables.
      </figcaption>
    </figure>
  );
}

export default function PleCharts({ compact = false }) {
  const [filterId, setFilterId] = useState('all');

  if (compact) {
    return (
      <div className={styles.showcase}>
        <div className={styles.compactPanel}>
          <div className={styles.compactTop}>
            <div>
              <p className={styles.compactSub}>
                Google Research &amp; Stanford PLE-Bench · Like-for-like on DeepSeek-V4.1-Flash
              </p>
              <h3 className={styles.compactTitle}>
                2.49× the score, 4.4× cheaper, and 2.2× quicker — like-for-like against all 8 published harnesses
              </h3>
            </div>
            <a href="/docs/benchmarks/ple" className={styles.btnPrimary}>
              Read the PLE-Bench study
            </a>
          </div>

          <div className={styles.compactStats}>
            <div className={styles.heroStat}>
              <strong>2.49× higher score</strong>
              <span>#1 of 9 harnesses on DeepSeek-V4.1-Flash (0.229 vs 0.092 CLI avg · +20.8% vs #1 opencode)</span>
            </div>
            <div className={styles.heroStat}>
              <strong>4.4× cheaper ($0.68)</strong>
              <span>vs $3.01 CLI average ($2.00–$4.07) · 7.5× cheaper than DeepSeek native dsh ($5.12)</span>
            </div>
            <div className={styles.heroStat}>
              <strong>2.2× quicker (101 min)</strong>
              <span>vs 219 min CLI average (160–314m) · 2.4× quicker than native dsh (243m)</span>
            </div>
            <div className={styles.heroStat}>
              <strong>+75.3% vs native dsh</strong>
              <span>Won 3 of 3 disciplines over DeepSeek&apos;s vendor harness · 114 proved contracts</span>
            </div>
          </div>
        </div>

        <PleSameModelComparison />
      </div>
    );
  }

  return (
    <div className={styles.showcase}>
      <PleDisciplineChart filterId={filterId} onSelectFilter={setFilterId} clipPrefix="ple-full" />
    </div>
  );
}

export function PleLanguageAblationDetails() {
  return (
    <div className={styles.showcase} id="language-ablation">
      <details className={styles.ablationDetails}>
        <summary className={styles.ablationSummary}>
          <span className={styles.ablationSummaryTitle}>
            <span>
              Controlled language-isolation ablation: AILANG vs Python inside the same harness (+39.0% across 3 of 3 disciplines)
            </span>
            <small>
              Isolates language &amp; contract verification from harness scaffolding on GLM 5.3 Flash (1-hour cap · ~175 turns · $0.74/task)
            </small>
          </span>
          <span className={styles.ablationSummaryCta}>Expand ablation study ▾</span>
        </summary>

        <div className={styles.ablationBody}>
          <p className={styles.ablationLead}>
            To test whether AILANG itself — rather than document parsing or harness orchestration alone — drives higher
            engineering accuracy, we also ran paired 1-hour trials on <code>GLM 5.3 Flash</code> holding the harness,
            parsed corpus, and ~175-turn budget constant while swapping only the design &amp; verification language (
            <strong>AILANG</strong> vs <strong>Python</strong>). AILANG won 3 of 3 disciplines (<strong>+39.0%</strong>{' '}
            mean lift, <code>0.2137</code> vs <code>0.1538</code>):
          </p>

          <PleCharts />

          <div className={styles.ablationTableWrap}>
            <table className={styles.ablationTable}>
              <thead>
                <tr>
                  <th>Discipline &amp; task</th>
                  <th>Deliverables produced</th>
                  <th className={styles.numCol}>Python</th>
                  <th className={styles.numCol}>AILANG</th>
                  <th className={styles.numCol}>Delta</th>
                  <th className={styles.numCol}>Turns (AILANG / Py)</th>
                  <th className={styles.numCol}>API cost</th>
                </tr>
              </thead>
              <tbody>
                <tr>
                  <td><strong>Structural</strong> (<code>seismic-diaphragm-shear</code>)</td>
                  <td>2× .xlsx, 1× .dxf, 1× .json, 1× .md</td>
                  <td className={styles.numCol}>0.1311</td>
                  <td className={styles.numCol}><strong>0.1765</strong></td>
                  <td className={styles.numCol}><strong>+34.6%</strong></td>
                  <td className={styles.numCol}>269 / 263</td>
                  <td className={styles.numCol}>$1.02</td>
                </tr>
                <tr>
                  <td><strong>Civil</strong> (<code>frame-extension-method</code>)</td>
                  <td>4× .csv, 1× .json, 1× .md</td>
                  <td className={styles.numCol}>0.2159</td>
                  <td className={styles.numCol}><strong>0.2933</strong></td>
                  <td className={styles.numCol}><strong>+35.8%</strong></td>
                  <td className={styles.numCol}><strong>136</strong> / 147</td>
                  <td className={styles.numCol}>$0.46</td>
                </tr>
                <tr>
                  <td><strong>Mechanical</strong> (<code>heat-rejection-life-cycle-cost</code>)</td>
                  <td>3× .xlsx, 3× .dxf, 1× .csv, 1× .md</td>
                  <td className={styles.numCol}>0.1143</td>
                  <td className={styles.numCol}><strong>0.1714</strong></td>
                  <td className={styles.numCol}><strong>+50.0%</strong></td>
                  <td className={styles.numCol}>127 / 116</td>
                  <td className={styles.numCol}>$0.73</td>
                </tr>
                <tr>
                  <td><strong>3-discipline mean</strong></td>
                  <td><strong>19 coordinated files across 3 packages</strong></td>
                  <td className={styles.numCol}>0.1538</td>
                  <td className={styles.numCol}><strong>0.2137</strong></td>
                  <td className={styles.numCol}><strong>+39.0%</strong></td>
                  <td className={styles.numCol}><strong>177 / 175</strong></td>
                  <td className={styles.numCol}><strong>$0.74</strong></td>
                </tr>
              </tbody>
            </table>
          </div>

          <PleLeaderboardContext />

          <PleCostProjector />
        </div>
      </details>
    </div>
  );
}
