### Fixed — Standard-mode eval cost now accounts for prompt caching

- **Claude rows no longer drop the cached prompt.** Anthropic's single-call path passed through
  `usage.input_tokens`, which is only the uncached remainder, and discarded the cache-read and
  cache-write counts. A 36K-token AILANG prompt recorded as ~200 input tokens, and the cache write
  (1.25x input price) cost $0. `Generate` now returns a cache-inclusive input count plus both cache
  buckets, as every other provider does. `std/ai` programs see the same: Claude `input_tokens` now
  includes cached tokens.
- **OpenAI cache writes are recorded.** `prompt_tokens_details.cache_write_tokens` (Chat
  Completions, the path GPT-6 models use) now fills `cache_creation_input_tokens`.
- **Cost is priced by bucket.** Standard-mode `cost_usd` charges fresh input, cache reads and cache
  writes at their declared registry rates (Mark, 2026-12-03), replacing the uncached-list-price
  "ceiling" of 2026-09-05, which understated Claude. A model with no declared cache rate is still
  charged the full input rate, so its numbers do not change.
- Measured while fixing: OpenAI's automatic cache is best-effort. Identical 36K-token Luna prompts
  hit in two of four cold sequences and missed in the other two; `prompt_cache_key` made no
  difference. Our parsing was correct, so OpenAI rows with zero cache reads are real misses.
