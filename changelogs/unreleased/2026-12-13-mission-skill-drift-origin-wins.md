### Changed — mission-control: when skill copies disagree, the copy equal to `origin/dev` wins (2026-12-13)

`SKILL.md`'s Repo Profile said the resolved-symlink copy of the skill's `resources/*.md` wins when it
disagrees with the pin's copy, on the premise that it is the newer one. Fleet iterations 197 and 198
measured the opposite: the symlink resolves to the main checkout, which sat 87 commits behind
`origin/dev`, so the rule told the controller to follow the stale rulebook, and it contradicted
`gate-1-observe.md` rule (c) ("read the origin version"). The rule now says the copy equal to
`origin/dev` wins. Text only; same line count.
