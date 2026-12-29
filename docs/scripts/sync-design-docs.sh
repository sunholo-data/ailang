#!/bin/bash
# sync-design-docs.sh - Generate design docs pages from source at build time
# This ensures documentation always reflects the actual design docs in the repo
#
# Each page is rendered in memory and written once, so an interrupted run leaves
# the previous page in place instead of a truncated one.

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DOCS_DIR="$(dirname "$SCRIPT_DIR")"
PROJECT_ROOT="$(dirname "$DOCS_DIR")"
DESIGN_DOCS_DIR="$PROJECT_ROOT/design_docs"

GITHUB_BASE="https://github.com/sunholo-data/ailang/blob/dev/design_docs"

# Output files
IMPLEMENTED_OUTPUT="$DOCS_DIR/docs/design-docs.md"
ROADMAP_OUTPUT="$DOCS_DIR/docs/roadmap/index.md"

# Set TITLE from a markdown file (first H1 heading, else the filename).
# Builtins only: this runs once per design doc, and there are well over a thousand.
extract_title() {
    local file="$1"
    local line
    TITLE=""
    while IFS= read -r line || [ -n "$line" ]; do
        case "$line" in
            "# "*)
                TITLE="${line#\# }"
                break
                ;;
        esac
    done < "$file"
    if [ -z "$TITLE" ]; then
        TITLE="${file##*/}"
        TITLE="${TITLE%.md}"
        TITLE="${TITLE//[_-]/ }"
    fi
}

# Sort versions in reverse semantic order
sort_versions() {
    sort -t'.' -k1,1Vr -k2,2nr -k3,3nr
}

# Print one section per version folder, setting total_docs and version_count.
# $1: folder under design_docs (implemented | planned), $2: heading prefix
render_versions() {
    local kind="$1"
    local prefix="$2"
    local version_dir doc header_done

    total_docs=0
    version_count=0

    for version_dir in $(ls -1 "$DESIGN_DOCS_DIR/$kind" 2>/dev/null | sort_versions); do
        [ -d "$DESIGN_DOCS_DIR/$kind/$version_dir" ] || continue

        header_done=""
        for doc in "$DESIGN_DOCS_DIR/$kind/$version_dir"/*.md; do
            [ -e "$doc" ] || continue
            if [ -z "$header_done" ]; then
                header_done=1
                version_count=$((version_count + 1))
                # v0_3_10 -> v0.3.10
                printf '\n## %s%s\n\n' "$prefix" "${version_dir//_/.}"
            fi
            extract_title "$doc"
            printf '%s\n' "- [$TITLE]($GITHUB_BASE/$kind/$version_dir/${doc##*/})"
            total_docs=$((total_docs + 1))
        done
    done
}

# Render implemented design docs page
render_implemented() {
    cat << 'EOF'
---
title: Design Documents
sidebar_position: 100
---

# Design Documents

This page is automatically generated from the [design_docs/implemented](https://github.com/sunholo-data/ailang/tree/dev/design_docs/implemented) directory. Each design document describes a feature, bug fix, or architectural decision that has been implemented.

EOF

    render_versions implemented ""

    cat << EOF

---

*Generated at build time. $total_docs design documents across $version_count versions.*
EOF
}

# Render roadmap page from planned design docs
render_roadmap() {
    cat << 'EOF'
---
title: Roadmap
sidebar_position: 1
---

# AILANG Roadmap

This page is automatically generated from the [design_docs/planned](https://github.com/sunholo-data/ailang/tree/dev/design_docs/planned) directory. Each item links to a detailed design document.

AILANG 1.0 has shipped, and the [Stability Promise](/docs/reference/stability) says what stays fixed across `1.x`. The version in a heading is the release a design was first filed against, not a delivery date. A design under an older version is still filed as planned, though parts of it may have shipped.

For completed features, see [Design Documents](/docs/design-docs).

EOF

    render_versions planned "Planned for "

    cat << 'EOF'

## Long-term Vision

AILANG is designed as a deterministic language for autonomous AI code synthesis. The long-term roadmap includes:

- **Structural Reflection** - Typed quasiquotes and AST manipulation
- **Schema Registry** - Machine-readable type and effect definitions
- **Capability Budgets** - Resource-bounded effects
- **Training Data Export** - Execution traces for AI self-training

For the complete vision, see [Why AILANG](/docs/why-ailang) and [Vision](/docs/vision).

EOF

    cat << EOF
---

*Generated at build time. $total_docs planned design documents across $version_count folders.*
EOF
}

# Render in full first, then write: $1 render function, $2 output file
write_page() {
    local content
    content="$("$1")"
    printf '%s\n' "$content" > "$2"
    echo "Generated $2 (${content##*$'\n'})"
}

# Main
echo "Syncing design docs..."
write_page render_implemented "$IMPLEMENTED_OUTPUT"
write_page render_roadmap "$ROADMAP_OUTPUT"
echo "Done!"
