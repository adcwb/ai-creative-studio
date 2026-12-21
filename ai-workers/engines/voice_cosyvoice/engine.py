"""CosyVoice 2/3 zero-shot voice cloning & TTS worker (Apache-2.0)."""

from __future__ import annotations

import base64
import io
import math
import struct
import wave
from dataclasses import dataclass

MIN_CLONE_SECONDS = 5.0
MAX_CLONE_SECONDS = 15.0


@dataclass(frozen=True)
class SynthesisResult:
    wav_bytes: bytes
    sample_rate: int
    duration_sec: float
    mode: str  # "cosyvoice_live" | "loopback_contract"

    def to_payload(self) -> dict:
        return {
            "audio_base64": base64.b64encode(self.wav_bytes).decode("ascii"),
            "mime_type": "audio/wav",
            "sample_rate": self.sample_rate,
            "duration_sec": round(self.duration_sec, 3),
            "mode": self.mode,
        }


def build_pcm16_wav(duration_sec: float = 0.6, sample_rate: int = 24000, freq_hz: float = 220.0) -> bytes:
    """Synthesizes a bounded deterministic RIFF/WAV tone for CI loopback contract verification."""
    frame_count = max(1, int(duration_sec * sample_rate))
    buf = io.BytesIO()
    with wave.open(buf, "wb") as wf:
        wf.setnchannels(1)
        wf.setsampwidth(2)
        wf.setframerate(sample_rate)
        samples = bytearray()
        for i in range(frame_count):
            val = int(4000.0 * math.sin(2.0 * math.pi * freq_hz * (i / sample_rate)))
            samples.extend(struct.pack("<h", val))
        wf.writeframes(bytes(samples))
    return buf.getvalue()


class CosyVoiceWorker:
    """Clean-room CosyVoice worker adapter with explicit 5-15s clone reference validation."""

    def __init__(self, weights_loaded: bool = False) -> None:
        self.weights_loaded = False  # A flag alone cannot load an inference backend.

    def health(self) -> dict:
        return {
            "status": "unavailable",
            "mode": "loopback_contract",
            "engine": "cosyvoice_2",
            "license": "Apache-2.0",
            "weights_loaded": self.weights_loaded,
        }

    def validate_clone_reference(self, duration_sec: float, reference_audio_url: str) -> None:
        if not reference_audio_url or not reference_audio_url.strip():
            raise ValueError("reference_audio_url must not be empty")
        if duration_sec < MIN_CLONE_SECONDS or duration_sec > MAX_CLONE_SECONDS:
            raise ValueError(
                f"Zero-shot clone requires {MIN_CLONE_SECONDS}-{MAX_CLONE_SECONDS}s audio, got {duration_sec}s"
            )

    def synthesize(
        self,
        text: str,
        voice_id: str,
        speed: float = 1.0,
        reference_duration_sec: float | None = None,
        reference_audio_url: str | None = None,
    ) -> SynthesisResult:
        if not text or not text.strip():
            raise ValueError("text must not be empty")
        if speed < 0.5 or speed > 2.0:
            raise ValueError("speed must be between 0.5 and 2.0")
        if reference_duration_sec is not None:
            self.validate_clone_reference(reference_duration_sec, reference_audio_url or "")

        est_duration = max(0.4, min(10.0, len(text.strip()) * 0.12 / speed))
        wav = build_pcm16_wav(duration_sec=est_duration, sample_rate=24000)
        mode = "loopback_contract"
        return SynthesisResult(wav_bytes=wav, sample_rate=24000, duration_sec=est_duration, mode=mode)
