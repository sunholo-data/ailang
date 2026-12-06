"""Unit tests for grade.py's pure helpers. Run: python3 -m pytest -q tools/thirdparty-bench/ple/test_grade.py"""
import json
import sys
from pathlib import Path

import pytest

sys.path.insert(0, str(Path(__file__).parent))
import grade  # noqa: E402

TOML = """
schema_version = "1.3"
artifacts = ["/filesystem/w__blind/output/submission.zip", "/filesystem/filesystem/w__blind/output/submission.zip"]
[metadata]
grading = "checks"
[verifier]
environment_mode = "separate"
network_mode = "no-network"
timeout_sec = 4800.0
[verifier.environment]
cpus = 4
memory_mb = 8192
"""


def test_parse_task_toml_reads_verifier_facts():
    f = grade.parse_task_toml(TOML)
    assert f["artifacts"][0] == "/filesystem/w__blind/output/submission.zip"
    assert f["timeout_sec"] == 4800.0 and f["cpus"] == 4 and f["memory_mb"] == 8192
    assert f["verifier_env"] == {} and f["grading"] == "checks"


def test_parse_task_toml_refuses_shared_mode():
    with pytest.raises(ValueError, match="separate"):
        grade.parse_task_toml(TOML.replace('environment_mode = "separate"', 'environment_mode = "shared"'))


def test_parse_task_toml_refuses_relative_artifact():
    with pytest.raises(ValueError, match="absolute"):
        grade.parse_task_toml(TOML.replace('"/filesystem/w__blind', '"filesystem/w__blind', 1))


def test_judge_task_is_refused():
    f = grade.parse_task_toml(TOML + '\n[verifier.env]\nJUDGE_MODEL = "x"\n')
    with pytest.raises(ValueError, match="judge"):
        grade.check_supported(f)


def test_task_image_verifier_is_refused():
    f = grade.parse_task_toml(TOML.replace('grading = "checks"', 'grading = "checks"\nverifier_image = "task"'))
    with pytest.raises(ValueError, match="verifier_image"):
        grade.check_supported(f)


def test_reward_json_wins_over_txt():
    r, d = grade.parse_reward('{"reward": 0.25, "x": 1}', "0.9")
    assert r == 0.25 and d["x"] == 1


def test_reward_txt_used_when_no_json():
    assert grade.parse_reward(None, " 0.5\n")[0] == 0.5


def test_no_reward_is_an_error_not_zero():
    with pytest.raises(ValueError, match="no reward"):
        grade.parse_reward(None, None)
    with pytest.raises(ValueError, match="'reward'"):
        grade.parse_reward('{"score": 1}', None)


def test_build_config_places_every_artifact_at_its_original_path_with_network_off():
    cfg = grade.build_config(grade.parse_task_toml(TOML))
    build, run = cfg["steps"]
    assert build["args"][:2] == ["build", "-q"] and build["args"][-1] == "tests"
    script = run["args"][1]
    assert "--network none" in script and "docker cp -q /workspace/root/." in script
    assert "cp /workspace/submission.zip /workspace/root/filesystem/w__blind/output/submission.zip" in script
    assert "/workspace/root/filesystem/filesystem/w__blind/output/submission.zip" in script
    assert "timeout 4800 docker start -a" in script
    assert cfg["timeout"] == f"{4800 + grade.BUILD_MARGIN_S}s"


def test_extract_grade_lines_ignores_everything_else():
    log = "Step #0: sha256:abc\nStep #1: GRADE_TEST_RC: 0\nnoise GRADE_x\nStep #1: GRADE_REWARD_JSON: {\"reward\": 0}\n"
    got = grade.extract_grade_lines(log)
    assert got == {"GRADE_TEST_RC": "0", "GRADE_REWARD_JSON": '{"reward": 0}'}
    assert json.loads(got["GRADE_REWARD_JSON"])["reward"] == 0
