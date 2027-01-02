#!/bin/bash
# sync-design-docs.sh - Generate design docs pages from source at build time
# This ensures documentation always reflects the actual design docs in the repo

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DOCS_DIR="$(dirname "$SCRIPT_DIR")"
PROJECT_ROOT="$(dirname "$DOCS_DIR")"
DESIGN_DOCS_DIR="$PROJECT_ROOT/design_docs"

GITHUB_BASE="https://github.com/sunholo-data/ailang/blob/dev/design_docs"

# Output files
IMPLEMENTED_OUTPUT="$DOCS_DIR/docs/design-docs.md"
ROADMAP_OUTPUT="$DOCS_DIR/docs/roadmap/index.md"

# Pages are built here, then renamed into place, so an interrupted run never
# leaves a truncated page. Same directories as the outputs: rename is atomic.
IMPLEMENTED_TMP="$IMPLEMENTED_OUTPUT.tmp.$$"
ROADMAP_TMP="$ROADMAP_OUTPUT.tmp.$$"
trap 'rm -f "$IMPLEMENTED_TMP" "$ROADMAP_TMP"' EXIT

# List a stage's docs as "rank<TAB>folder<TAB>path": folders newest first, files
# by name ignoring case. LC_ALL=C keeps the order the same on every machine.
list_docs() {
    local stage_dir="$DESIGN_DOCS_DIR/$1"
    local rank=0 folder doc

    ls -1 "$stage_dir" | LC_ALL=C sort -t'.' -k1,1Vr -k2,2nr -k3,3nr |
        while IFS= read -r folder; do
            rank=$((rank + 1))
            for doc in "$stage_dir/$folder"/*.md; do
                [ -e "$doc" ] || continue
                printf '%s\t%s\t%s\n' "$rank" "$folder" "$doc"
            done
        done | LC_ALL=C sort -t "$(printf '\t')" -k1,1n -k3,3f
}

# Turn list_docs output into one section per folder. A doc's title is its first
# H1, or its filename if it has none. One awk process reads every file; starting
# processes per doc made this step take longer than 9 seconds.
render_sections() {
    LC_ALL=C awk -F '\t' -v base="$GITHUB_BASE/$1" -v anchors="$2" '
        !NF { next }
        $2 != folder {
            folder = $2
            version = folder
            gsub(/_/, ".", version)
            anchor = ""
            if (anchors == "yes") {
                # Preserve links to the old "Planned for ..." headings.
                id = version
                gsub(/\./, "", id)
                anchor = " {#planned-for-" id "}"
            }
            printf "\n## %s%s\n\n", version, anchor
        }
        {
            path = $3
            filename = path
            sub(/^.*\//, "", filename)

            title = ""
            while ((getline line < path) > 0) {
                if (line ~ /^# /) {
                    title = substr(line, 3)
                    break
                }
            }
            close(path)
            if (title == "") {
                title = filename
                sub(/\.md$/, "", title)
                gsub(/[_-]/, " ", title)
            }

            printf "- [%s](%s/%s/%s)\n", title, base, folder, filename
        }
    '
}

count_docs() {
    printf '%s\n' "$1" | awk 'NF { n++ } END { print n + 0 }'
}

count_folders() {
    printf '%s\n' "$1" | awk -F '\t' 'NF && $2 != prev { n++; prev = $2 } END { print n + 0 }'
}

# Generate implemented design docs page
generate_implemented() {
    local docs total_docs version_count
    docs=$(list_docs implemented)
    total_docs=$(count_docs "$docs")
    version_count=$(count_folders "$docs")

    {
        cat << 'EOF'
---
title: Design Documents
sidebar_position: 100
---

# Design Documents

This page is automatically generated from the [design_docs/implemented](https://github.com/sunholo-data/ailang/tree/dev/design_docs/implemented) directory. Each design document describes a feature, bug fix, or architectural decision that has been implemented.

EOF

        printf '%s\n' "$docs" | render_sections implemented no

        # Add summary at the end
        cat << EOF

---

*Generated at build time. $total_docs design documents across $version_count versions.*
EOF
    } > "$IMPLEMENTED_TMP"
    mv -f "$IMPLEMENTED_TMP" "$IMPLEMENTED_OUTPUT"

    echo "Generated $IMPLEMENTED_OUTPUT ($total_docs docs, $version_count versions)"
}

# Generate roadmap page from planned design docs
generate_roadmap() {
    local docs total_docs folder_count
    # Includes both version and topic directories
    docs=$(list_docs planned)
    total_docs=$(count_docs "$docs")
    folder_count=$(count_folders "$docs")

    {
        cat << 'EOF'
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

        printf '%s\n' "$docs" | render_sections planned yes

        # Add vision section
        cat << 'EOF'

## Long-term Vision

AILANG is designed as a deterministic language for autonomous AI code synthesis. The long-term roadmap includes:

- **Structural Reflection** - Typed quasiquotes and AST manipulation
- **Schema Registry** - Machine-readable type and effect definitions
- **Capability Budgets** - Resource-bounded effects
- **Training Data Export** - Execution traces for AI self-training

For the complete vision, see [Why AILANG](/docs/why-ailang) and [Vision](/docs/vision).

EOF

        # Add footer
        cat << EOF
---

*Generated at build time. $total_docs documents across $folder_count folders.*
EOF
    } > "$ROADMAP_TMP"
    mv -f "$ROADMAP_TMP" "$ROADMAP_OUTPUT"

    echo "Generated $ROADMAP_OUTPUT ($total_docs docs, $folder_count folders)"
}

# Main
echo "Syncing design docs..."
generate_implemented
generate_roadmap
echo "Done!"
