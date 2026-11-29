import base64
from pathlib import Path

import pytest

from engines.asr_funasr import FunASRWorker
from engines.voice_cosyvoice import CosyVoiceWorker


def test_pyproject_commercial_license_purity():
    import tomllib

    raw = (Path(__file__).resolve().parents[1] / "pyproject.toml").read_text(encoding="utf-8")
    data = tomllib.loads(raw)
    deps: list[str] = list(data.get("project", {}).get("dependencies", []))
    for extra in data.get("project", {}).get("optional-dependencies", {}).values():
        deps.extend(extra)
    joined_deps = "\n".join(deps).lower()
    assert "insightface" not in joined_deps
    for bad in ("agpl", "gpl-3", "gplv3"):
        assert bad not in joined_deps


def test_cosyvoice_clone_bounds_and_loopback_wav():
    worker = CosyVoiceWorker(weights_loaded=False)
    assert worker.health()["engine"] == "cosyvoice_2"

    with pytest.raises(ValueError):
        worker.validate_clone_reference(2.5, "s3://voice/short.wav")

    res = worker.synthesize(
        text="欢迎收看企业科普专栏。",
        voice_id="voice_corp_narrator",
        speed=1.0,
        reference_duration_sec=8.0,
        reference_audio_url="s3://voice/ref.wav",
    )
    payload = res.to_payload()
    assert payload["mode"] == "loopback_contract"
    raw = base64.b64decode(payload["audio_base64"])
    assert raw[:4] == b"RIFF" and b"WAVE" in raw[:16]


def test_funasr_diarization_hotwords_and_word_timestamps():
    worker = FunASRWorker(weights_loaded=False)
    assert worker.health()["engine"] == "funasr"

    res = worker.transcribe(
        source_media_url="s3://media/sample.mp4",
        language="zh-CN",
        hotwords=["映创"],
        diarization_enabled=True,
    )
    assert res["mode"] == "loopback_contract"
    seg = res["segments"][0]
    assert seg["speaker"] == "说话人 1"
    words = seg["words"]
    assert len(words) > 0
    for w in words:
        assert seg["start_ms"] <= w["start_ms"] <= w["end_ms"] <= seg["end_ms"]
