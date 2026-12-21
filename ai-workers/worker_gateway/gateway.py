"""Unified GPU node heartbeat registration and multi-engine dispatch gateway."""

from __future__ import annotations

from datetime import datetime, timezone

from engines.asr_funasr import FunASRWorker
from engines.avatar_echomimic import EchoMimicV2Worker
from engines.avatar_flashhead_rtc import FlashHeadRTCWorker
from engines.avatar_musetalk import MuseTalkWorker
from engines.voice_cosyvoice import CosyVoiceWorker


class WorkerGateway:
    """Manages heartbeat telemetry and routes tasks to commercial-safe GPU inference engines."""

    def __init__(self, node_code: str = "gpu-local-01", weights_loaded: bool = False) -> None:
        self.node_code = node_code
        self.voice = CosyVoiceWorker(weights_loaded=weights_loaded)
        self.asr = FunASRWorker(weights_loaded=weights_loaded)
        self.musetalk = MuseTalkWorker(weights_loaded=weights_loaded)
        self.echomimic = EchoMimicV2Worker(weights_loaded=weights_loaded)
        self.flashhead = FlashHeadRTCWorker(weights_loaded=weights_loaded)

    def heartbeat_payload(self, active_leases: int = 0) -> dict:
        return {
            "node_code": self.node_code,
            "status": "unavailable",
            "mode": "loopback_contract",
            "supported_engines": [],
            "contract_engines": [
                "cosyvoice_2",
                "funasr",
                "musetalk_1_5",
                "echomimic_v2",
                "flashhead_rtc",
            ],
            "active_leases": active_leases,
            "reported_at": datetime.now(timezone.utc).isoformat(),
            "engines": {
                "cosyvoice_2": self.voice.health(),
                "funasr": self.asr.health(),
                "musetalk_1_5": self.musetalk.health(),
                "echomimic_v2": self.echomimic.health(),
                "flashhead_rtc": self.flashhead.health(),
            },
        }

    def dispatch(self, engine: str, payload: dict) -> dict:
        if engine == "cosyvoice_2":
            return self.voice.synthesize(
                text=str(payload.get("text", "")),
                voice_id=str(payload.get("voice_id", "voice_corp_narrator")),
                speed=float(payload.get("speed", 1.0)),
                reference_duration_sec=float(payload.get("reference_duration_sec", 8.0)),
                reference_audio_url=str(payload.get("reference_audio_url", "s3://studio/ref.wav")),
            ).to_payload()
        if engine == "funasr":
            return self.asr.transcribe(
                source_media_url=str(payload.get("source_media_url", "s3://studio/media.mp4")),
                language=str(payload.get("language", "zh-CN")),
                hotwords=list(payload.get("hotwords", [])),
                diarization_enabled=bool(payload.get("diarization_enabled", True)),
            )
        if engine == "musetalk_1_5":
            return self.musetalk.synthesize_video(**payload)
        if engine == "echomimic_v2":
            return self.echomimic.synthesize_portrait(**payload)
        if engine == "flashhead_rtc":
            return self.flashhead.negotiate_offer(**payload)
        raise ValueError(f"unsupported engine: {engine}")
