#!/bin/bash
# sync-design-docs.sh - Generate design docs pages from source at build time
# This ensures documentation always reflects the actual design docs in the repo

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DOCS_DIR="$(dirname "$SCRIPT_DIR")"
PROJECT_ROOT="$(dirname "$DOCS_DIR")"
DESIGN_DOCS_DIR="$PROJECT_ROOT/design_docs"

GITHUB_BASE="https://github.com/sunholo-data/ailang/blob/dev/design_docs"

# Output files
IMPLEMENTED_OUTPUT="$DOCS_DIR/docs/design-docs.md"
ROADMAP_OUTPUT="$DOCS_DIR/docs/roadmap/index.md"

# Set REPLY to title from markdown file (first H1 heading) without forking per file
extract_title_var() {
    local file="$1" line
    REPLY=""
    while IFS= read -r line || [ -n "$line" ]; do
        case "$line" in
            "# "*)
                REPLY="${line#\# }"
                break
                ;;
        esac
    done < "$file" 2>/dev/null
    if [ -z "$REPLY" ]; then
        REPLY="${file##*/}"
        REPLY="${REPLY%.md}"
        REPLY="${REPLY//_/ }"
        REPLY="${REPLY//-/ }"
    fi
}

# Convert version folder name to display version (v0_3_10 -> v0.3.10)
format_version() {
    echo "$1" | sed 's/_/./g'
}

# Sort versions in reverse semantic order
sort_versions() {
    while read -r version; do
        echo "$version"
    done | sort -t'.' -k1,1Vr -k2,2nr -k3,3nr
}

# Generate implemented design docs page
generate_implemented() {
    local tmp="${IMPLEMENTED_OUTPUT}.tmp.$$"
    cat > "$tmp" << 'EOF'
---
title: Design Documents
sidebar_position: 100
---

# Design Documents

This page is automatically generated from the [design_docs/implemented](https://github.com/sunholo-data/ailang/tree/dev/design_docs/implemented) directory. Each design document describes a feature, bug fix, or architectural decision that has been implemented.

EOF

    # Get all version directories sorted
    local versions
    versions=$(ls -1 "$DESIGN_DOCS_DIR/implemented" 2>/dev/null | sort_versions)

    local total_docs=0
    local version_count=0

    for version_dir in $versions; do
        local version_path="$DESIGN_DOCS_DIR/implemented/$version_dir"
        [ -d "$version_path" ] || continue

        local display_version="${version_dir//_/.}"

        # Get all markdown files in this version
        local docs
        docs=$(ls -1 "$version_path"/*.md 2>/dev/null || true)
        [ -z "$docs" ] && continue

        version_count=$((version_count + 1))

        echo ""
        echo "## $display_version"
        echo ""

        for doc in $docs; do
            local filename
            filename=${doc##*/}
            extract_title_var "$doc"
            local title="$REPLY"
            local github_link="$GITHUB_BASE/implemented/$version_dir/$filename"

            echo "- [$title]($github_link)"
            total_docs=$((total_docs + 1))
        done
    done >> "$tmp"

    # Add summary at the end
    cat >> "$tmp" << EOF

---

*Generated at build time. $total_docs design documents across $version_count versions.*
EOF

    mv "$tmp" "$IMPLEMENTED_OUTPUT"
    echo "Generated $IMPLEMENTED_OUTPUT ($total_docs docs, $version_count versions)"
}

# Generate roadmap page from planned design docs
generate_roadmap() {
    local tmp="${ROADMAP_OUTPUT}.tmp.$$"
    cat > "$tmp" << 'EOF'
---
title: Roadmap
sidebar_position: 1
---

# AILANG Roadmap

Browse proposals and issue reports by folder in [design_docs/planned](https://github.com/sunholo-data/ailang/tree/dev/design_docs/planned). Some folders use a version number, others a topic. A version label records where the document was filed and may refer to a release that already shipped.

For completed work, see [Design Documents](/docs/design-docs).

## AILANG 1.0 {#what-gates-v10}

AILANG v1.0.0 shipped on December 9, 2026. See [What 1.0 Means](/docs/why-1-0) for release details and the [Stability Promise](/docs/reference/stability) for compatibility guarantees.

EOF

    # Include both version and topic directories
    local versions
    versions=$(ls -1 "$DESIGN_DOCS_DIR/planned" 2>/dev/null | sort_versions)

    local total_docs=0
    local folder_count=0

    for version_dir in $versions; do
        local version_path="$DESIGN_DOCS_DIR/planned/$version_dir"
        [ -d "$version_path" ] || continue

        local display_version="${version_dir//_/.}"

        # Get all markdown files in this version
        local docs
        docs=$(ls -1 "$version_path"/*.md 2>/dev/null || true)
        [ -z "$docs" ] && continue

        folder_count=$((folder_count + 1))

        echo ""
        # Preserve links to the old "Planned for ..." headings.
        echo "## $display_version {#planned-for-${display_version//./}}"
        echo ""

        for doc in $docs; do
            local filename
            filename=${doc##*/}
            extract_title_var "$doc"
            local title="$REPLY"
            local github_link="$GITHUB_BASE/planned/$version_dir/$filename"

            echo "- [$title]($github_link)"
            total_docs=$((total_docs + 1))
        done
    done >> "$tmp"

    # Add vision section
    cat >> "$tmp" << 'EOF'

## Long-term Vision

AILANG is designed as a deterministic language for autonomous AI code synthesis. The long-term roadmap includes:

- **Structural Reflection** - Typed quasiquotes and AST manipulation
- **Schema Registry** - Machine-readable type and effect definitions
- **Capability Budgets** - Resource-bounded effects
- **Training Data Export** - Execution traces for AI self-training

For the complete vision, see [Why AILANG](/docs/why-ailang) and [Vision](/docs/vision).

EOF

    # Add footer
    cat >> "$tmp" << EOF
---

*Generated at build time. $total_docs documents across $folder_count folders.*
EOF

    mv "$tmp" "$ROADMAP_OUTPUT"
    echo "Generated $ROADMAP_OUTPUT ($total_docs docs, $folder_count folders)"
}

# Main
echo "Syncing design docs..."
generate_implemented
generate_roadmap
echo "Done!"
