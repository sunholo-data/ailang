### Added — onboarding measures which AILANG a model already knows (2026-12-28)

`.claude/skills/model-manager/scripts/ailang_profile.ail` reads eval runs made with different prompts and suggests the
smallest prompt that was good enough for each model. Results go in a new `ailang_profile` block in `models.yml`, which the
registry validates and nothing reads yet, so no default changes. GPT-6.3 Astra, GPT-6.2 Sol and Gemini 4 Argon mostly
failed first tries on `++` for strings; the new one-sentence prompt `note-string-concat` took them from 12 of 59 right first
time to 58 of 59. Design: `design_docs/planned/m-scaffold-by-strength.md`.
