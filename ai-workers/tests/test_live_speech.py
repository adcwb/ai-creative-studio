import base64
import io
import shutil
import subprocess
from unittest.mock import MagicMock
import wave

import pytest

from worker_gateway.speech import SpeechInference, load_speech_models


def test_unconfigured_models_cannot_dispatch(monkeypatch):
    monkeypatch.delenv("STUDIO_FUNASR_DIR", raising=False)
    monkeypatch.delenv("STUDIO_COSYVOICE_DIR", raising=False)
    assert load_speech_models() == {}
    with pytest.raises(KeyError):
        SpeechInference({}).dispatch("funasr", {})


@pytest.mark.skipif(not shutil.which("ffmpeg"), reason="ffmpeg unavailable")
def test_inference_decodes_audio_and_checks_speaker_and_timing():
    buf = io.BytesIO()
    with wave.open(buf, "wb") as stream:
        stream.setparams((1, 2, 16000, 0, "NONE", "not compressed"))
        stream.writeframes(bytes(32000))
    source = "data:audio/wav;base64," + base64.b64encode(buf.getvalue()).decode("ascii")

    class SpeechModel:
        def generate(self, input, **kwargs):
            with wave.open(input, "rb") as audio:
                assert audio.getnframes() == 16000
            assert kwargs["hotword"] == "Studio"
            return [{"sentence_info": [{"text": "你好。", "spk": 1, "start": 10, "end": 800,
                                        "timestamp": [[10, 310], [310, 800]]}]}]

    gateway = SpeechInference({"funasr": SpeechModel(), "cosyvoice_2": object()})
    response = gateway.dispatch("funasr", {"source_media_url": source, "hotwords": ["Studio"],
                                           "diarization_enabled": True})
    assert response["segments"][0]["speaker"] == "说话人 2"
    assert response["segments"][0]["words"][1]["end_ms"] == 800
    with pytest.raises(ValueError, match="Reference duration"):
        gateway.dispatch("cosyvoice_2", {"reference_audio_url": source, "reference_duration_sec": 9})


@pytest.mark.skipif(not shutil.which("ffmpeg"), reason="ffmpeg unavailable")
def test_zero_shot_uses_measured_reference_and_returns_playable_audio(tmp_path):
    reference = tmp_path / "reference.m4a"
    subprocess.run(["ffmpeg", "-v", "error", "-f", "lavfi", "-i", "sine=duration=6",
                    "-c:a", "aac", str(reference)], check=True)
    payload = {"reference_audio_url": "data:audio/mp4;base64," + base64.b64encode(reference.read_bytes()).decode(),
               "reference_transcript": "reference", "text": "voice test", "speed": 1.25, "pause_ms": 100}

    class VoiceModel:
        sample_rate = 24000

        def inference_zero_shot(self, text, prompt, source, stream, speed):
            assert (text, prompt, stream, speed) == ("voice test", "reference", False, 1.25)
            with wave.open(source, "rb") as ref:
                assert ref.getframerate() == 16000
                assert 95000 < ref.getnframes() < 97000
            tensor = MagicMock()
            samples = tensor.detach().cpu().flatten().clamp(-1, 1)
            (samples * 32767).short().numpy().tobytes.return_value = b"\x10\x00" * 2400
            yield {"tts_speech": tensor}

    gateway = SpeechInference({"cosyvoice_2": VoiceModel()})
    with pytest.raises(ValueError, match="reference transcript"):
        gateway.dispatch("cosyvoice_2", {**payload, "reference_transcript": ""})
    output = gateway.dispatch("cosyvoice_2", payload)
    with wave.open(io.BytesIO(base64.b64decode(output["audio_base64"])), "rb") as audio:
        assert audio.getframerate() == 24000
        assert audio.getnframes() == 4800
        assert audio.readframes(2400) == b"\x10\x00" * 2400
        assert audio.readframes(2400) == bytes(4800)
