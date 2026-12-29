### Added — Golden wire-equivalence fixtures & `PackageCodecRunner` seam

- Added shared golden wire-equivalence fixtures (`pkg/ai/openai/testdata/wire_equivalence.json`) and tests (`pkg/ai/openai/wire_equivalence_test.go`) covering OpenAI `/v1/responses` (`store: false`, `include: ["reasoning.encrypted_content"]`, disjoint `OutputTokens`/`ReasonTokens`, refusal), Chat Completions, and Hermes `<tool_call>` recovery.
- Added boundary-safe `PackageCodecRequest`, `PackageCodecRunner`, and `WithPackageCodecRunner` on `pkg/ai/configdriven.Provider` so hosts can dispatch schema v2 `request_shape = "package"` steps without introducing runtime imports into `pkg/ai/configdriven`.
