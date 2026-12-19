#!/usr/bin/env python3
"""Unit tests for Symbiosis Clause 1 three-version tracking in build_model_card.py
and tools/finetune/ailang_12b_releases.json.
"""
import hashlib
import json
import os
import subprocess
import sys
import tempfile
import unittest

import build_model_card as bmc

FINETUNE_DIR = os.path.dirname(os.path.abspath(__file__))
REPO_ROOT = os.path.abspath(os.path.join(FINETUNE_DIR, "..", ".."))


class TestBuildModelCardThreeVersions(unittest.TestCase):
    def test_release_manifest_sync_with_prompts_and_registry(self):
        manifest_path = os.path.join(FINETUNE_DIR, "ailang_12b_releases.json")
        with open(manifest_path, encoding="utf-8") as f:
            manifest = json.load(f)
        self.assertEqual(manifest["schema"], "ailang.symbiosis.release_manifest/v1")
        self.assertEqual(manifest["current_release"], "v1.1.0")

        versions_json_path = os.path.join(REPO_ROOT, "prompts", "versions.json")
        with open(versions_json_path, encoding="utf-8") as vf:
            prompt_versions = json.load(vf)["versions"]

        models_yml_path = os.path.join(REPO_ROOT, "internal", "modelreg", "models.yml")
        with open(models_yml_path, encoding="utf-8") as mf:
            models_yml_text = mf.read()

        heldout_path = os.path.join(FINETUNE_DIR, "heldout.json")
        with open(heldout_path, encoding="utf-8") as hf:
            heldout = json.load(hf)

        for entry in manifest["releases"]:
            bmc.validate_release_entry(entry)
            tv = entry["three_versions"]
            prompt_ver = tv["prompt_version"]
            self.assertIn(prompt_ver, prompt_versions)

            prompt_file = os.path.join(REPO_ROOT, tv["prompt_file"])
            self.assertTrue(os.path.isfile(prompt_file), f"missing {prompt_file}")
            with open(prompt_file, "rb") as pf:
                actual_sha = hashlib.sha256(pf.read()).hexdigest()
            self.assertEqual(tv["prompt_sha256"], actual_sha)
            self.assertEqual(tv["prompt_sha256"], prompt_versions[prompt_ver]["hash"])

            eval_model_id = entry["eval_model_id"]
            self.assertIn(f"  {eval_model_id}:", models_yml_text)

            hb = entry["heldout_baseline"]
            self.assertEqual(hb["benchmarks"], len(heldout[hb["tier"]]))

    def test_d_ft_23_and_clause1_validation_rejects_bad_entries(self):
        good = bmc.load_release_entry()
        bad_name = dict(good, display_name="AILANG Gemma 12B")
        with self.assertRaisesRegex(ValueError, "D-FT-23"):
            bmc.validate_release_entry(bad_name)

        bad_tm = dict(good, trademark_notice="")
        with self.assertRaisesRegex(ValueError, "D-FT-23"):
            bmc.validate_release_entry(bad_tm)

        for missing_key in ("language_version", "prompt_version", "prompt_sha256", "harness_profile"):
            tv = dict(good["three_versions"])
            tv[missing_key] = ""
            bad_tv = dict(good, three_versions=tv)
            with self.assertRaisesRegex(ValueError, "Clause 1"):
                bmc.validate_release_entry(bad_tv)

    def test_build_card_and_pin_cli_for_bf16_and_mlx4bit(self):
        script = os.path.join(FINETUNE_DIR, "build_model_card.py")
        with tempfile.TemporaryDirectory() as td:
            for variant, expected_repo in (
                ("bf16", "Sunholo/ailang-gemma-4-12b"),
                ("mlx-4bit", "Sunholo/ailang-gemma-4-12b-mlx-4bit"),
            ):
                out_md = os.path.join(td, f"README_{variant}.md")
                out_pin = os.path.join(td, f"pin_{variant}.json")
                proc = subprocess.run(
                    [
                        sys.executable,
                        "-I",
                        script,
                        "--variant",
                        variant,
                        "--release",
                        "v1.1.0",
                        "--pin-out",
                        out_pin,
                        "--out",
                        out_md,
                    ],
                    capture_output=True,
                    text=True,
                    check=True,
                )
                self.assertIn("Wrote", proc.stdout)
                with open(out_md, encoding="utf-8") as f:
                    md = f.read()
                self.assertIn("ailang_version: v1.0.0", md)
                self.assertIn("ailang_prompt_version: ft-compact-v1", md)
                self.assertIn("ailang_harness_profile: motoko:ollama_12b", md)
                self.assertIn("## Trained Version Pin (Symbiosis Clause 1)", md)
                self.assertIn("# AILANG 12B (`v1.1.0`)", md)
                self.assertIn("Gemma is a trademark of Google LLC.", md)
                self.assertIn(expected_repo, md)

                with open(out_pin, encoding="utf-8") as pf:
                    pin = json.load(pf)
                self.assertEqual(pin["schema"], "ailang.symbiosis.version_pin/v1")
                self.assertEqual(pin["repository"], expected_repo)
                self.assertEqual(pin["three_versions"]["language_version"], "v1.0.0")
                self.assertEqual(pin["three_versions"]["prompt_version"], "ft-compact-v1")
                self.assertEqual(pin["three_versions"]["harness_profile"], "motoko:ollama_12b")


if __name__ == "__main__":
    unittest.main()
