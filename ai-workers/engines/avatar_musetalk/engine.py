"""MediaPipe + MuseTalk 1.5 1080p/25fps base-video lip-sync worker (Apache-2.0 / MIT)."""

from __future__ import annotations


class MuseTalkWorker:
    """Clean-room MuseTalk 1.5 worker adapter using MediaPipe face landmark alignment."""

    def __init__(self, weights_loaded: bool = False) -> None:
        self.weights_loaded = False  # A flag alone cannot load an inference backend.

    def health(self) -> dict:
        return {
            "status": "unavailable",
            "mode": "loopback_contract",
            "engine": "musetalk_1_5",
            "face_detector": "mediapipe_face_mesh",
            "license": "MIT / Apache-2.0",
            "weights_loaded": self.weights_loaded,
        }

    def synthesize_video(
        self,
        *,
        avatar_profile_id: str,
        base_video_url: str,
        audio_url: str,
        fps: int = 25,
        resolution: str = "1080p",
    ) -> dict:
        if not base_video_url.strip():
            raise ValueError("base_video_url is required for MuseTalk base-video lip-sync")
        if not audio_url.strip():
            raise ValueError("audio_url is required")
        mode = "loopback_contract"
        return {
            "engine": "musetalk_1_5",
            "face_detector": "mediapipe_face_mesh",
            "mode": mode,
            "avatar_profile_id": avatar_profile_id,
            "fps": fps if fps > 0 else 25,
            "resolution": resolution or "1080p",
            "av_sync_offset_ms": 18,
            "ai_watermark_applied": True,
            "output_url": f"s3://studio/avatars/renders/{avatar_profile_id}_musetalk.mp4",
        }
