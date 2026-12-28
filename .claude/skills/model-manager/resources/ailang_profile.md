# Measure which AILANG a model already knows (suggestion only)

Strong models carry an old AILANG in their training data; one sentence can replace the full prompt.
Two sets of benchmarks that do not overlap, **no self-repair**, one output directory per prompt:

```bash
# 1. Learn: ~15 benchmarks, one-line prompt. Its errors say what a note should cover.
ailang eval-suite --models <m> --benchmarks <set-A> --langs ailang --self-repair=false --prompt-version ft-none --output /tmp/p/learn
# 2. Test: 10 OTHER benchmarks, 2 trials, once per prompt.
for v in ft-none note-string-concat; do
  ailang eval-suite --models <m> --benchmarks <set-B> --langs ailang --self-repair=false --trials 2 --prompt-version $v --output /tmp/p/$v
done
# 3. Smallest prompt first. Refuses overlapping sets.
AILANG_RELAX_MODULES=1 ailang run --quiet --caps IO,FS,Env --entry main \
  .claude/skills/model-manager/scripts/ailang_profile.ail /tmp/p/learn /tmp/p/ft-none /tmp/p/note-string-concat
```

Paste the printed `ailang_profile` block into the model's row. Do not type one by hand, and do not set
`default_prompt_version` from it yet (D9 in `design_docs/planned/m-scaffold-by-strength.md`). A new note is one sentence
about the most common error, added to `prompts/versions.json` as its own version. Longer notes have done worse.
