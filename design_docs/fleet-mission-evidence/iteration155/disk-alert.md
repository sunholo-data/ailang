**Rig disk is full: 150-500 MB free of 926 GiB (fleet iteration 155, 2026-11-30 ~07:25 CET)**

Measured with `df -k /System/Volumes/Data`: 885 GiB used, 156,200 KB free at 07:24. `git worktree add` failed with `No space left on device` part-way through checkout.

Largest directories (`du -skx`):
- `~/Library/Caches/go-build`: **219 G**, the Go build cache, all rebuildable
- `~/.ollama`: 119 G (models)
- `~/.cache/huggingface`: 91 G
- `~/dev/sunholo-data`: 89 G
- `~/.ailang`: 64 G (observatory.db alone is 3.1 G and over its own threshold)
- `~/go`: 21 G
- `~/.ailang-driver-pin`: 13 G (53 worktrees)

Every mission loop, every `go build` and every `git worktree add` on the rig will fail until space is freed. The fleet loop has deleted nothing: a shared cache wipe affects live sessions and other missions, so it is your call.

**Ask (one word):** run `go clean -cache` on the rig (frees about 219 G; the next builds are slower while the cache refills)? Options: yes, which clears it; or no, which leaves loops failing on ENOSPC until something else frees space. Recommendation: yes. Default if unanswered: nothing is deleted.

🤖 Generated with [Claude Code](https://claude.com/claude-code)
