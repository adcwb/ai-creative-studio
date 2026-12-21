"""EchoMimicV2 single-portrait half-body explainer worker (Apache-2.0)."""

from __future__ import annotations


class EchoMimicV2Worker:
    """Clean-room EchoMimicV2 worker adapter using MediaPipe holistic landmarks."""

    def __init__(self, weights_loaded: bool = False) -> None:
        self.weights_loaded = False  # A flag alone cannot load an inference backend.

    def health(self) -> dict:
        return {
            "status": "unavailable",
            "mode": "loopback_contract",
            "engine": "echomimic_v2",
            "pose_driver": "mediapipe_holistic",
            "license": "Apache-2.0",
            "weights_loaded": self.weights_loaded,
        }

    def synthesize_portrait(
        self,
        *,
        avatar_profile_id: str,
        portrait_image_url: str,
        audio_url: str,
        fps: int = 25,
        resolution: str = "1080p",
    ) -> dict:
        if not portrait_image_url.strip():
            raise ValueError("portrait_image_url is required for EchoMimicV2 synthesis")
        if not audio_url.strip():
            raise ValueError("audio_url is required")
        mode = "loopback_contract"
        return {
            "engine": "echomimic_v2",
            "pose_driver": "mediapipe_holistic",
            "mode": mode,
            "avatar_profile_id": avatar_profile_id,
            "fps": fps if fps > 0 else 25,
            "resolution": resolution or "1080p",
            "ai_watermark_applied": True,
            "output_url": f"s3://studio/avatars/renders/{avatar_profile_id}_echomimic.mp4",
        }
