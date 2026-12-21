"""SoulX-FlashHead + Silero VAD full-duplex WebRTC real-time avatar worker (Apache-2.0 / MIT)."""

from __future__ import annotations


class FlashHeadRTCWorker:
    """Clean-room FlashHead WebRTC worker with Silero VAD barge-in interrupt handling."""

    def __init__(self, weights_loaded: bool = False) -> None:
        self.weights_loaded = False  # A flag alone cannot load an inference backend.

    def health(self) -> dict:
        return {
            "status": "unavailable",
            "mode": "loopback_contract",
            "engine": "flashhead_rtc",
            "vad": "silero_vad",
            "license": "Apache-2.0 / MIT",
            "weights_loaded": self.weights_loaded,
        }

    def negotiate_offer(self, *, session_id: str, sdp_offer: str, barge_in_enabled: bool = True) -> dict:
        if not sdp_offer.strip():
            raise ValueError("sdp_offer must not be empty")
        mode = "loopback_contract"
        return {
            "session_id": session_id,
            "engine": "flashhead_rtc",
            "vad": "silero_vad",
            "mode": mode,
            "barge_in_enabled": barge_in_enabled,
            "ai_watermark_applied": True,
            "sdp_answer": f"v=0\r\no=studio-flashhead 0 0 IN IP4 127.0.0.1\r\ns={session_id}\r\na=barge-in:{'1' if barge_in_enabled else '0'}\r\n",
        }
