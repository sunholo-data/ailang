import React from 'react';
import Link from '@docusaurus/Link';
import {
  Cpu,
  Copy,
  Check,
  ArrowRight,
  ExternalLink,
  Sparkles,
  BookOpen,
  BarChart3,
} from 'lucide-react';

// Structured catalog so newly trained models flip from `evaluating` to `live`
// in one place once Held-Out 24 and ELO gates clear and weights publish.
export const LOCAL_MODELS = [
  {
    id: 'ailang-12b',
    name: 'AILANG 12B',
    version: 'v1.1.0',
    status: 'live',
    statusLabel: 'Available Now',
    license: 'Apache 2.0',
    base: 'Fine-tuned Gemma 4 12B (dense)',
    tagline:
      'Runs locally on 16–24 GB laptops with a 2k-token compact prompt (13× smaller than the 27k teaching prompt) using runtime ailang docs lookup and Z3 contract checks.',
    accent: '#e73c17',
    stats: [
      { label: 'Held-Out Core', value: '75.0%', detail: 'Motoko agent (2k prompt)' },
      { label: 'Agent ELO', value: '1,686', detail: 'Zero-leak held-out panel' },
      { label: 'Footprint', value: '7–13 GB', detail: 'nvfp4 / mxfp8 / MLX 4-bit' },
    ],
    command: 'ollama run marked/ailang-gemma-4-12b',
    links: [
      {
        label: 'Model Guide & Uses',
        to: '/docs/models/ailang-12b',
        external: false,
        primary: true,
      },
      {
        label: 'Ollama Hub',
        href: 'https://ollama.com/marked/ailang-gemma-4-12b',
        external: true,
      },
      {
        label: 'Hugging Face',
        href: 'https://huggingface.co/Sunholo/ailang-gemma-4-12b',
        external: true,
      },
      {
        label: 'MLX 4-bit',
        href: 'https://huggingface.co/Sunholo/ailang-gemma-4-12b-mlx-4bit',
        external: true,
      },
    ],
  },
  {
    id: 'ailang-35b-a3b',
    name: 'Qwen4 35B-A3B (Tier-2 Study)',
    version: 'Stock Base',
    status: 'evaluating',
    statusLabel: 'SFT Parked · Stock Base Recommended',
    license: 'Apache 2.0',
    base: 'Untrained Qwen4 35B-A3B MoE (3B active) · 3 SFT rounds logged',
    tagline:
      'We only publish fine-tunes that beat the untrained base: stock qwen4:35b-a3b already hits 87.5% Held-Out 24 (2,270 ELO) at 84.6 tok/s (23 GB VRAM @ 4×128k), outperforming three LoRA SFT rounds (16/24).',
    accent: '#2c7a7b',
    stats: [
      { label: 'Stock Held-Out 24', value: '87.5%', detail: '21/24 (2,270 Agent ELO)' },
      { label: 'Local Speed', value: '84.6 tok/s', detail: '104.1 tok/s @ 4×128k (23 GB)' },
      { label: '3-Round SFT Study', value: 'Parked', detail: 'v3 16/24 · RL/GRPO next' },
    ],
    command: 'ollama run qwen4:35b-a3b',
    commandNote: 'Requires Ollama >= 0.40.21 on internal NVMe SSD (stock upstream weights)',
    links: [
      {
        label: '3-Round Field Notes',
        to: '/docs/finetuning/qwen4-35b-a3b',
        external: false,
        primary: true,
      },
      {
        label: 'Tier-2 Serving Guide',
        to: '/docs/models/ailang-35b-a3b',
        external: false,
      },
      {
        label: 'Open-Model ELO',
        to: '/docs/benchmarks/os-model-leaderboard',
        external: false,
      },
    ],
  },
];

export default function LocalModels() {
  const [copiedId, setCopiedId] = React.useState(null);

  const copyCommand = (id, text) => {
    if (typeof navigator !== 'undefined' && navigator.clipboard) {
      navigator.clipboard.writeText(text);
      setCopiedId(id);
      setTimeout(() => setCopiedId(null), 2000);
    }
  };

  return (
    <section className="local-models-section" id="models">
      <div className="local-models-container">
        <div className="local-models-header">
          <div className="local-models-eyebrow">
            <Sparkles size={14} />
            <span>Open-Weight Local Models · $0 Marginal Cost</span>
          </div>
          <h2 className="local-models-title">Run AILANG Models Locally</h2>
          <p className="local-models-subtitle">
            Purpose-trained open-weight models that know AILANG natively — no 27k-token system
            prompt required. Run offline on Apple Silicon or desktop GPUs with Ollama and MLX.
          </p>
        </div>

        <div className="local-models-grid">
          {LOCAL_MODELS.map((model) => {
            const isLive = model.status === 'live';
            return (
              <div
                key={model.id}
                className={`local-model-card ${isLive ? 'is-live' : 'is-evaluating'}`}
              >
                <div className="local-model-top">
                  <div className="local-model-badges">
                    <span
                      className={`local-model-status ${isLive ? 'status-live' : 'status-eval'}`}
                    >
                      <span className="status-dot" />
                      {model.statusLabel}
                    </span>
                    <span className="local-model-license">{model.license}</span>
                  </div>
                  <div className="local-model-heading">
                    <h3 className="local-model-name">
                      {model.name} <span className="local-model-ver">{model.version}</span>
                    </h3>
                    <p className="local-model-base">{model.base}</p>
                  </div>
                </div>

                <p className="local-model-tagline">{model.tagline}</p>

                <div className="local-model-stats">
                  {model.stats.map((stat) => (
                    <div key={stat.label} className="local-model-stat">
                      <span className="stat-label">{stat.label}</span>
                      <strong className="stat-value">{stat.value}</strong>
                      <span className="stat-detail">{stat.detail}</span>
                    </div>
                  ))}
                </div>

                <div className={`local-model-cmd ${!isLive ? 'cmd-upcoming' : ''}`}>
                  <div className="cmd-row">
                    <code>{model.command}</code>
                    {isLive ? (
                      <button
                        type="button"
                        className="cmd-copy-btn"
                        aria-label={`Copy ${model.name} Ollama command`}
                        onClick={() => copyCommand(model.id, model.command)}
                      >
                        {copiedId === model.id ? <Check size={15} /> : <Copy size={15} />}
                      </button>
                    ) : (
                      <span className="cmd-upcoming-tag">Stock</span>
                    )}
                  </div>
                  {model.commandNote && (
                    <span className="cmd-note">{model.commandNote}</span>
                  )}
                </div>

                <div className="local-model-links">
                  {model.links.map((item) =>
                    item.external ? (
                      <a
                        key={item.label}
                        href={item.href}
                        target="_blank"
                        rel="noopener noreferrer"
                        className={`local-model-btn ${item.primary ? 'btn-primary' : 'btn-secondary'}`}
                      >
                        <span>{item.label}</span>
                        <ExternalLink size={14} />
                      </a>
                    ) : (
                      <Link
                        key={item.label}
                        to={item.to}
                        className={`local-model-btn ${item.primary ? 'btn-primary' : 'btn-secondary'}`}
                      >
                        <span>{item.label}</span>
                        <ArrowRight size={14} />
                      </Link>
                    )
                  )}
                </div>
              </div>
            );
          })}
        </div>

        <div className="local-models-footer">
          <div className="local-models-footer-links">
            <Link to="/docs/models" className="local-models-footer-link">
              <Cpu size={16} />
              <span>All Local Models &amp; Use Cases</span>
              <ArrowRight size={14} />
            </Link>
            <Link to="/docs/benchmarks/os-model-leaderboard" className="local-models-footer-link">
              <BarChart3 size={16} />
              <span>Local Model Leaderboard &amp; ELO</span>
              <ArrowRight size={14} />
            </Link>
            <Link to="/docs/finetuning" className="local-models-footer-link">
              <BookOpen size={16} />
              <span>Fine-Tuning Engineering Log</span>
              <ArrowRight size={14} />
            </Link>
          </div>
          <p className="local-models-footnote">
            System prompt CLI: <code>ailang prompt --version ft-compact-v1</code> · Gemma is a
            trademark of Google LLC.
          </p>
        </div>
      </div>

      <style>{`
        .local-models-section {
          padding: 5.5rem 2rem;
          background: linear-gradient(180deg, #0d121a 0%, #111824 100%);
          border-top: 1px solid rgba(255, 255, 255, 0.06);
          border-bottom: 1px solid rgba(255, 255, 255, 0.06);
        }

        .local-models-container {
          max-width: 1140px;
          margin: 0 auto;
        }

        .local-models-header {
          text-align: center;
          margin-bottom: 3rem;
        }

        .local-models-eyebrow {
          display: inline-flex;
          align-items: center;
          gap: 0.45rem;
          padding: 0.4rem 0.9rem;
          border-radius: 999px;
          background: rgba(44, 122, 123, 0.16);
          border: 1px solid rgba(78, 205, 196, 0.35);
          color: #4ecdc4;
          font-family: 'Montserrat', sans-serif;
          font-weight: 600;
          font-size: 0.8rem;
          margin-bottom: 1.1rem;
        }

        .local-models-title {
          font-family: 'Montserrat', sans-serif;
          font-weight: 800;
          font-size: clamp(1.9rem, 4.5vw, 2.85rem);
          color: #ffffff;
          margin: 0 0 0.85rem 0;
        }

        .local-models-subtitle {
          font-size: 1.08rem;
          color: rgba(255, 255, 255, 0.72);
          max-width: 680px;
          margin: 0 auto;
          line-height: 1.65;
        }

        .local-models-grid {
          display: grid;
          grid-template-columns: repeat(2, 1fr);
          gap: 1.75rem;
          margin-bottom: 2.5rem;
        }

        @media (max-width: 860px) {
          .local-models-grid {
            grid-template-columns: 1fr;
          }
        }

        .local-model-card {
          background: rgba(255, 255, 255, 0.03);
          border: 1px solid rgba(255, 255, 255, 0.1);
          border-radius: 16px;
          padding: 1.75rem;
          display: flex;
          flex-direction: column;
          gap: 1.25rem;
          transition: border-color 0.2s ease, transform 0.2s ease, box-shadow 0.2s ease;
        }

        .local-model-card.is-live {
          border-color: rgba(231, 60, 23, 0.38);
          box-shadow: 0 12px 32px rgba(231, 60, 23, 0.08);
        }

        .local-model-card.is-evaluating {
          border-color: rgba(78, 205, 196, 0.3);
        }

        .local-model-card:hover {
          transform: translateY(-3px);
          border-color: rgba(255, 90, 60, 0.65);
          box-shadow: 0 16px 36px rgba(0, 0, 0, 0.3);
        }

        .local-model-card.is-evaluating:hover {
          border-color: rgba(78, 205, 196, 0.6);
        }

        .local-model-badges {
          display: flex;
          align-items: center;
          justify-content: space-between;
          gap: 0.5rem;
          flex-wrap: wrap;
          margin-bottom: 0.75rem;
        }

        .local-model-status {
          display: inline-flex;
          align-items: center;
          gap: 0.45rem;
          padding: 0.28rem 0.7rem;
          border-radius: 999px;
          font-family: 'Montserrat', sans-serif;
          font-size: 0.75rem;
          font-weight: 700;
          letter-spacing: 0.01em;
        }

        .status-live {
          background: rgba(39, 202, 64, 0.15);
          border: 1px solid rgba(39, 202, 64, 0.38);
          color: #68e37c;
        }

        .status-eval {
          background: rgba(78, 205, 196, 0.14);
          border: 1px solid rgba(78, 205, 196, 0.35);
          color: #4ecdc4;
        }

        .status-dot {
          width: 7px;
          height: 7px;
          border-radius: 50%;
          background: currentColor;
        }

        .local-model-license {
          font-family: 'JetBrains Mono', monospace;
          font-size: 0.75rem;
          color: rgba(255, 255, 255, 0.6);
          background: rgba(255, 255, 255, 0.06);
          padding: 0.22rem 0.55rem;
          border-radius: 6px;
        }

        .local-model-name {
          font-family: 'Montserrat', sans-serif;
          font-weight: 800;
          font-size: 1.55rem;
          color: #ffffff;
          margin: 0 0 0.25rem 0;
          display: flex;
          align-items: baseline;
          gap: 0.55rem;
          flex-wrap: wrap;
        }

        .local-model-ver {
          font-family: 'JetBrains Mono', monospace;
          font-size: 0.85rem;
          font-weight: 600;
          color: rgba(255, 255, 255, 0.55);
        }

        .local-model-base {
          font-size: 0.88rem;
          color: rgba(255, 255, 255, 0.62);
          margin: 0;
        }

        .local-model-tagline {
          font-size: 0.94rem;
          line-height: 1.6;
          color: rgba(255, 255, 255, 0.8);
          margin: 0;
        }

        .local-model-stats {
          display: grid;
          grid-template-columns: repeat(3, 1fr);
          gap: 0.75rem;
        }

        @media (max-width: 520px) {
          .local-model-stats {
            grid-template-columns: 1fr;
          }
        }

        .local-model-stat {
          background: rgba(0, 0, 0, 0.28);
          border: 1px solid rgba(255, 255, 255, 0.07);
          border-radius: 10px;
          padding: 0.75rem 0.85rem;
          display: flex;
          flex-direction: column;
          gap: 0.2rem;
        }

        .stat-label {
          font-size: 0.72rem;
          text-transform: uppercase;
          letter-spacing: 0.04em;
          color: rgba(255, 255, 255, 0.52);
          font-weight: 600;
        }

        .stat-value {
          font-family: 'Montserrat', sans-serif;
          font-size: 1.15rem;
          font-weight: 800;
          color: #ffffff;
        }

        .stat-detail {
          font-size: 0.74rem;
          color: rgba(255, 255, 255, 0.58);
          line-height: 1.3;
        }

        .local-model-cmd {
          background: #0a0e14;
          border: 1px solid rgba(255, 255, 255, 0.12);
          border-radius: 10px;
          padding: 0.75rem 0.95rem;
        }

        .local-model-cmd.cmd-upcoming {
          border-style: dashed;
          border-color: rgba(78, 205, 196, 0.3);
        }

        .cmd-row {
          display: flex;
          align-items: center;
          justify-content: space-between;
          gap: 0.75rem;
        }

        .cmd-row code {
          font-family: 'JetBrains Mono', monospace;
          font-size: 0.85rem;
          color: #f1f5f9;
          background: transparent;
          border: none;
          padding: 0;
          word-break: break-all;
        }

        .cmd-upcoming .cmd-row code {
          color: rgba(241, 245, 249, 0.65);
        }

        .cmd-copy-btn {
          background: rgba(255, 255, 255, 0.08);
          border: none;
          border-radius: 6px;
          padding: 0.42rem;
          color: rgba(255, 255, 255, 0.8);
          cursor: pointer;
          flex-shrink: 0;
          display: inline-flex;
          align-items: center;
          justify-content: center;
          transition: background 0.15s ease, color 0.15s ease;
        }

        .cmd-copy-btn:hover {
          background: rgba(255, 255, 255, 0.18);
          color: #ffffff;
        }

        .cmd-upcoming-tag {
          font-family: 'JetBrains Mono', monospace;
          font-size: 0.7rem;
          text-transform: uppercase;
          color: #4ecdc4;
          background: rgba(78, 205, 196, 0.12);
          padding: 0.2rem 0.5rem;
          border-radius: 5px;
          flex-shrink: 0;
        }

        .cmd-note {
          display: block;
          margin-top: 0.4rem;
          font-size: 0.76rem;
          color: rgba(255, 255, 255, 0.5);
        }

        .local-model-links {
          display: flex;
          flex-wrap: wrap;
          gap: 0.6rem;
          margin-top: auto;
        }

        .local-model-btn {
          display: inline-flex;
          align-items: center;
          gap: 0.4rem;
          padding: 0.55rem 0.95rem;
          border-radius: 8px;
          font-family: 'Montserrat', sans-serif;
          font-size: 0.85rem;
          font-weight: 600;
          text-decoration: none;
          transition: all 0.2s ease;
        }

        .local-model-btn.btn-primary {
          background: linear-gradient(135deg, #e73c17, #dd6b20);
          color: #ffffff;
        }

        .local-model-btn.btn-primary:hover {
          color: #ffffff;
          text-decoration: none;
          transform: translateY(-1px);
          box-shadow: 0 6px 18px rgba(231, 60, 23, 0.35);
        }

        .local-model-card.is-evaluating .local-model-btn.btn-primary {
          background: rgba(44, 122, 123, 0.25);
          border: 1px solid rgba(78, 205, 196, 0.45);
          color: #4ecdc4;
        }

        .local-model-card.is-evaluating .local-model-btn.btn-primary:hover {
          background: rgba(44, 122, 123, 0.38);
          color: #7ee8df;
          box-shadow: 0 6px 18px rgba(44, 122, 123, 0.25);
        }

        .local-model-btn.btn-secondary {
          background: rgba(255, 255, 255, 0.06);
          border: 1px solid rgba(255, 255, 255, 0.14);
          color: rgba(255, 255, 255, 0.88);
        }

        .local-model-btn.btn-secondary:hover {
          background: rgba(255, 255, 255, 0.12);
          border-color: rgba(255, 255, 255, 0.28);
          color: #ffffff;
          text-decoration: none;
        }

        .local-models-footer {
          text-align: center;
          display: flex;
          flex-direction: column;
          align-items: center;
          gap: 1rem;
        }

        .local-models-footer-links {
          display: flex;
          flex-wrap: wrap;
          justify-content: center;
          gap: 1.5rem;
        }

        .local-models-footer-link {
          display: inline-flex;
          align-items: center;
          gap: 0.45rem;
          color: #ff6b4a;
          font-weight: 600;
          font-size: 0.94rem;
          text-decoration: none;
          transition: gap 0.15s ease, color 0.15s ease;
        }

        .local-models-footer-link:hover {
          color: #ff8b70;
          text-decoration: none;
          gap: 0.65rem;
        }

        .local-models-footnote {
          font-size: 0.82rem;
          color: rgba(255, 255, 255, 0.48);
          margin: 0;
        }

        .local-models-footnote code {
          background: rgba(255, 255, 255, 0.08);
          color: rgba(255, 255, 255, 0.78);
          padding: 0.12rem 0.4rem;
          border-radius: 4px;
          font-size: 0.8rem;
          border: none;
        }
      `}</style>
    </section>
  );
}
