#!/usr/bin/env python3
"""Unit tests for tools/finetune/build_dataset.py (TST-CORPUS-06)."""
import json
import os
import sys
import tempfile
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
if HERE not in sys.path:
    sys.path.insert(0, HERE)

import build_dataset  # noqa: E402


# TST-CORPUS-06
class TestBuildDataset(unittest.TestCase):
    def test_load_manifest_without_pyyaml(self):
        manifest_path = os.path.join(HERE, "corpus_manifest.yaml")
        data = build_dataset.load_manifest(manifest_path)
        self.assertEqual(data["schema_version"], 2)
        self.assertIn("qwen4-35b-a3b-32k", data["profiles"])
        self.assertIn("gemma4-12b-v1.2-16k", data["profiles"])
        q4 = data["profiles"]["qwen4-35b-a3b-32k"]
        self.assertEqual(q4["target_model"], "Qwen/Qwen4-35B-A3B")
        self.assertAlmostEqual(sum(q4["bucket_weights"].values()), 1.0, places=5)

    def test_deterministic_assembly_disjoint_groups_and_provenance(self):
        manifest_path = os.path.join(HERE, "corpus_manifest.yaml")
        with tempfile.TemporaryDirectory() as td:
            shard_path = os.path.join(td, "fixture_shard.jsonl")
            rows = []
            buckets = [
                "synth_pkg_edit",
                "single_file_multiturn",
                "synth_cli_discovery",
                "z3_contract_pair",
                "repo_module",
            ]
            for idx in range(40):
                b = buckets[idx % len(buckets)]
                fg = f"pkg:demo_pkg_{idx // 2}"  # pairs of 2 share a family_group
                code = f"module demo/m{idx}\nexport pure func f{idx}(x: int) -> int = x + {idx}\n"
                rows.append(
                    {
                        "id": f"item_{idx}",
                        "bucket": b,
                        "family_group": fg,
                        "source_path": f"packages/demo_{idx // 2}/m{idx}.ail",
                        "norm_sha256": build_dataset._fallback_norm_sha256(code),
                        "messages": [
                            {"role": "system", "content": "sys"},
                            {"role": "user", "content": f"implement m{idx}"},
                            {
                                "role": "assistant",
                                "reasoning_content": f"Plan function f{idx} cleanly.",
                                "content": f"```ailang\n{code}```",
                                "tool_calls": [],
                                "weight": 1,
                            },
                        ],
                    }
                )
            # Inject an exact duplicate norm_sha256 in same bucket to verify dedup
            rows.append(dict(rows[0], id="item_0_dup"))
            with open(shard_path, "w", encoding="utf-8") as f:
                for r in rows:
                    f.write(json.dumps(r) + "\n")

            out1 = os.path.join(td, "out1")
            out2 = os.path.join(td, "out2")
            p1 = build_dataset.build_dataset(
                manifest_path=manifest_path,
                profile_name="qwen4-35b-a3b-32k",
                out_dir=out1,
                extra_shards=[shard_path],
                run_live_extractors=False,
            )
            p2 = build_dataset.build_dataset(
                manifest_path=manifest_path,
                profile_name="qwen4-35b-a3b-32k",
                out_dir=out2,
                extra_shards=[shard_path],
                run_live_extractors=False,
            )

            self.assertEqual(p1["quarantine_gate"], "PASS")
            self.assertEqual(p1["violations_count"], 0)
            self.assertEqual(p1["counts"]["train_rows"] + p1["counts"]["valid_rows"], 40)
            self.assertGreaterEqual(p1["counts"]["valid_rows"], 1)
            # Byte-identical deterministic train/valid digests across runs
            self.assertEqual(p1["sha256"]["train_jsonl_sha256"], p2["sha256"]["train_jsonl_sha256"])
            self.assertEqual(p1["sha256"]["valid_jsonl_sha256"], p2["sha256"]["valid_jsonl_sha256"])

            with open(os.path.join(out1, "train.jsonl"), encoding="utf-8") as ft:
                train_groups = {json.loads(ln)["family_group"] for ln in ft if ln.strip()}
            with open(os.path.join(out1, "valid.jsonl"), encoding="utf-8") as fv:
                valid_groups = {json.loads(ln)["family_group"] for ln in fv if ln.strip()}
            self.assertEqual(train_groups & valid_groups, set(), "family_group leaked across train/valid")


if __name__ == "__main__":
    unittest.main()
