### Fixed — `gpt6-luna` agent runs no longer cost-killed after a few cents

The row had no `budgets:` block, so agent mode fell back to the default cost formula, about $0.022 at Luna's
prices, and killed every codex run at $0.02–0.05. It now has the GPT-6 work-gate budget (3.0M tokens; $0.36).
