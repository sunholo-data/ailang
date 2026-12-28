import React, { useEffect, useState } from 'react';
import { usePackageDetail } from '@site/src/hooks/useRegistryData';
import styles from './styles.module.css';

/**
 * PackageDetail — renders on static package pages.
 * Shows static data immediately (no spinner), hydrates with live version timeline + provenance.
 */
export default function PackageDetail({ packageName, staticData }) {
  const [vendor, name] = packageName.split('/');
  const { data: liveDetail, stale } = usePackageDetail(vendor, name);

  const exports = staticData?.exports || [];
  const deps = staticData?.dependencies || [];
  const dependents = liveDetail?.dependents || [];
  const versions = liveDetail?.versions || [];

  return (
    <div className={styles.detail}>
      {stale && (
        <div className={styles.staleBanner}>
          Live data unavailable — showing cached information.
        </div>
      )}

      <WithdrawnNotice index={liveDetail?.index || staticData} />

      {/* Source / Docs / License links */}
      <PackageLinks detail={liveDetail} staticData={staticData} />

      <DeclaredLicence index={liveDetail?.index} />

      <AgentGuide packageName={packageName} hasAgentDoc={staticData?.has_agent_doc} />

      <div className={styles.detailGrid}>
        {/* Exports */}
        <div className={styles.detailSection}>
          <div className={styles.sectionTitle}>Exported Modules</div>
          {exports.length > 0 ? (
            <ul className={styles.exportList}>
              {exports.map((exp) => <li key={exp}>{exp}</li>)}
            </ul>
          ) : (
            <p style={{ fontSize: '0.85rem', color: 'var(--ifm-color-emphasis-500)' }}>
              No exports listed.
            </p>
          )}
        </div>

        {/* Dependencies & Dependents */}
        <div className={styles.detailSection}>
          <div className={styles.sectionTitle}>Dependencies</div>
          {deps.length > 0 ? (
            deps.map((dep) => (
              <a key={dep} href={`/docs/packages/${dep.replace('/', '/')}`} className={styles.depLink}>
                {dep}
              </a>
            ))
          ) : (
            <p style={{ fontSize: '0.85rem', color: 'var(--ifm-color-emphasis-500)' }}>
              No dependencies (pure standalone package).
            </p>
          )}

          {dependents.length > 0 && (
            <>
              <div className={styles.sectionTitle} style={{ marginTop: '1rem' }}>Used By</div>
              {dependents.map((dep) => (
                <a key={dep} href={`/docs/packages/${dep.replace('/', '/')}`} className={styles.depLink}>
                  {dep}
                </a>
              ))}
            </>
          )}
        </div>
      </div>

      {/* Version Timeline */}
      {versions.length > 0 && (
        <>
          <h3>Version History</h3>
          <VersionTimeline versions={versions} latest={liveDetail?.index?.latest} />
        </>
      )}

      {versions.length === 0 && !stale && (
        <p style={{ fontSize: '0.85rem', color: 'var(--ifm-color-emphasis-500)', fontStyle: 'italic' }}>
          Loading version history from registry...
        </p>
      )}
    </div>
  );
}

function AgentGuide({ packageName, hasAgentDoc }) {
  const [content, setContent] = useState(null);
  const [missing, setMissing] = useState(!hasAgentDoc);
  const [expanded, setExpanded] = useState(true);

  useEffect(() => {
    if (!hasAgentDoc) return undefined;
    let active = true;
    fetch(`/registry/${packageName}/AGENT.md`)
      .then((response) => { if (!response.ok) throw new Error(`HTTP ${response.status}`); return response.text(); })
      .then((text) => { if (active) { setContent(text); setExpanded(text.length <= 2048); } })
      .catch(() => { if (active) setMissing(true); });
    return () => { active = false; };
  }, [packageName, hasAgentDoc]);

  return (
    <div className={styles.detailSection}>
      <div className={styles.sectionTitle}>Agent Guide (AGENT.md)</div>
      {missing && <p className={styles.agentDocPlaceholder}>This package ships no AGENT.md (PUB020 flags this at publish).</p>}
      {!missing && content === null && <p className={styles.agentDocPlaceholder}>Loading agent guide…</p>}
      {content !== null && <>
        <button className={styles.agentDocToggle} onClick={() => setExpanded(!expanded)}>{expanded ? 'Hide guide' : 'Show guide'}</button>
        {expanded && <pre className={styles.agentDocPanel}>{content}</pre>}
      </>}
    </div>
  );
}

// Hidden and removed versions, with the registry's public note for each.
function WithdrawnNotice({ index }) {
  const withdrawn = Object.entries(index?.withdrawn || {});
  if (withdrawn.length === 0) return null;
  return (
    <div className={styles.staleBanner}>
      {!index.latest && <p>No version of this package is available.</p>}
      {withdrawn.map(([version, status]) => (
        <div key={version}>
          v{version} is {status.state} ({(status.date || '').slice(0, 10)}, {status.category}): {status.note}
        </div>
      ))}
    </div>
  );
}

// The licence and sources of the latest version, always as the author's statement.
// Hidden until the registry has a declared licence for the package.
function DeclaredLicence({ index }) {
  if (!index?.license) return null;
  const { attribution } = index;
  const relations = Object.entries(attribution?.relations || {});
  let sources = 'not declared';
  if (relations.length > 0) sources = relations.map(([relation, count]) => `${relation} ${count}`).join(', ');
  else if (attribution?.sources === 'none') sources = 'none';
  return (
    <p style={{ fontSize: '0.85rem' }}>
      Declared by the author: licence {index.license}; sources: {sources}
      {attribution?.ai ? `; AI: ${attribution.ai}` : ''}
    </p>
  );
}

function PackageLinks({ detail, staticData }) {
  const repo = detail?.index?.repository || staticData?.repository;
  const homepage = detail?.index?.homepage || staticData?.homepage;
  const licenseUrl = detail?.index?.license_url || staticData?.license_url;

  if (!repo && !homepage && !licenseUrl) return null;

  return (
    <div style={{ display: 'flex', gap: '1rem', flexWrap: 'wrap', marginBottom: '1rem' }}>
      {repo && (
        <a href={repo} target="_blank" rel="noopener noreferrer" className={styles.depLink} style={{ display: 'inline-flex', alignItems: 'center', gap: '0.35rem' }}>
          Source Code &#8599;
        </a>
      )}
      {homepage && (
        <a href={homepage} target="_blank" rel="noopener noreferrer" className={styles.depLink} style={{ display: 'inline-flex', alignItems: 'center', gap: '0.35rem' }}>
          Documentation &#8599;
        </a>
      )}
      {licenseUrl && (
        <a href={licenseUrl} target="_blank" rel="noopener noreferrer" className={styles.depLink} style={{ display: 'inline-flex', alignItems: 'center', gap: '0.35rem' }}>
          License &#8599;
        </a>
      )}
    </div>
  );
}

function VersionTimeline({ versions, latest }) {
  return (
    <div className={styles.timeline}>
      {[...versions].reverse().map((v) => (
        <TimelineEntry key={v.version} entry={v} isLatest={v.version === latest} />
      ))}
    </div>
  );
}

function TimelineEntry({ entry, isLatest }) {
  const [showProvenance, setShowProvenance] = useState(false);
  const meta = entry.metadata;
  const history = entry.history;
  const provenance = meta?.provenance;

  const publishDate = meta?.published_at
    ? new Date(meta.published_at).toLocaleDateString('en-US', {
        year: 'numeric', month: 'short', day: 'numeric',
      })
    : 'Unknown date';

  const sizeKB = meta?.tarball_size_bytes
    ? `${(meta.tarball_size_bytes / 1024).toFixed(1)} KB`
    : null;

  return (
    <div className={styles.timelineEntry}>
      <div className={`${styles.timelineDot} ${isLatest ? '' : styles.timelineDotOld}`} />

      <div className={styles.timelineHeader}>
        <span className={styles.timelineVersion}>v{entry.version}</span>
        {entry.status && <span className={styles.timelineDate}>{entry.status.state}</span>}
        <span className={styles.timelineDate}>{publishDate}</span>
        {meta?.published_by && (
          <span className={styles.timelineAuthor}>by {meta.published_by}</span>
        )}
      </div>

      {(history?.summary || meta?.manifest?.ai_summary) && (
        <div className={styles.timelineSummary}>
          &ldquo;{history?.summary || meta?.manifest?.ai_summary}&rdquo;
        </div>
      )}

      <div className={styles.timelineMeta}>
        {provenance?.change_class && (
          <span>Class {provenance.change_class}</span>
        )}
        {provenance?.auto_approved && <span>auto-approved</span>}
        {sizeKB && <span>{sizeKB}</span>}
      </div>

      {(provenance || meta?.content_hash) && (
        <button
          className={styles.provenanceToggle}
          onClick={() => setShowProvenance(!showProvenance)}
        >
          {showProvenance ? '▾ Hide Provenance' : '▸ View Provenance'}
        </button>
      )}

      {showProvenance && <ProvenancePanel metadata={meta} history={history} />}
    </div>
  );
}

function ProvenancePanel({ metadata, history }) {
  const p = metadata?.provenance;
  const v = metadata?.validation;

  return (
    <div className={styles.provenance}>
      <div className={styles.provenanceGrid}>
        {/* Validation */}
        {v && (
          <div>
            <div className={styles.sectionTitle}>Validation</div>
            <ul className={styles.validationList}>
              <li className={v.compiles ? styles.checkPass : styles.checkFail}>
                {v.compiles ? '✓' : '✗'} Compiles
              </li>
              <li className={v.effects_valid ? styles.checkPass : styles.checkFail}>
                {v.effects_valid ? '✓' : '✗'} Effects valid
              </li>
              <li>
                {v.contracts_verified}/{v.contracts_total} contracts verified
                {v.contracts_skipped > 0 && ` (${v.contracts_skipped} skipped)`}
              </li>
              {v.ailang_version && <li>AILANG {v.ailang_version}</li>}
            </ul>
          </div>
        )}

        {/* Hashes */}
        <div>
          <div className={styles.sectionTitle}>Hashes</div>
          {metadata?.content_hash && (
            <div className={styles.provenanceField}>
              <span className={styles.provenanceLabel}>Content</span>
              <span className={styles.hashValue}>{metadata.content_hash}</span>
            </div>
          )}
          {metadata?.interface_hash && (
            <div className={styles.provenanceField} style={{ marginTop: '0.4rem' }}>
              <span className={styles.provenanceLabel}>Interface</span>
              <span className={styles.hashValue}>{metadata.interface_hash}</span>
            </div>
          )}
          {metadata?.tarball_hash && (
            <div className={styles.provenanceField} style={{ marginTop: '0.4rem' }}>
              <span className={styles.provenanceLabel}>Tarball</span>
              <span className={styles.hashValue}>{metadata.tarball_hash}</span>
            </div>
          )}
        </div>
      </div>

      {/* Provenance Chain */}
      {p && (
        <div className={styles.provenanceGrid}>
          {p.trigger_message_id && (
            <div className={styles.provenanceField}>
              <span className={styles.provenanceLabel}>Trigger</span>
              <span className={styles.provenanceValue}>{p.trigger_message_id}</span>
            </div>
          )}
          {p.change_class && (
            <div className={styles.provenanceField}>
              <span className={styles.provenanceLabel}>Change Class</span>
              <span className={styles.provenanceValue}>
                {p.change_class} {p.auto_approved ? '(auto-approved)' : `(approved by ${p.approved_by || 'unknown'})`}
              </span>
            </div>
          )}
          {p.previous_version && (
            <div className={styles.provenanceField}>
              <span className={styles.provenanceLabel}>Previous</span>
              <span className={styles.provenanceValue}>v{p.previous_version}</span>
            </div>
          )}
          {p.agent_trace_id && (
            <div className={styles.provenanceField}>
              <span className={styles.provenanceLabel}>Trace</span>
              <span className={styles.hashValue}>{p.agent_trace_id}</span>
            </div>
          )}
        </div>
      )}

      {/* Message Trail */}
      {history?.messages && history.messages.length > 0 && (
        <div className={styles.messageTrail}>
          <div className={styles.sectionTitle}>Message Trail</div>
          {history.messages.map((msg, i) => (
            <div key={i} className={styles.messageEntry}>
              <span className={styles.messageTime}>
                {msg.timestamp ? new Date(msg.timestamp).toLocaleTimeString('en-US', { hour: '2-digit', minute: '2-digit' }) : ''}
              </span>
              <span className={styles.messageKind}>[{msg.kind}]</span>
              <span className={styles.messageDetail}>
                {msg.title || msg.detail}
              </span>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
