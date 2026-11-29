from pathlib import Path

import pytest

from engines.avatar_echomimic import EchoMimicV2Worker
from engines.avatar_flashhead_rtc import FlashHeadRTCWorker
from engines.avatar_musetalk import MuseTalkWorker


def test_avatar_engines_zero_banned_imports():
    engines_root = Path(__file__).resolve().parents[1] / "engines"
    for py_file in engines_root.rglob("*.py"):
        text = py_file.read_text(encoding="utf-8").lower()
        assert "insightface" not in text, f"banned dependency found in {py_file}"
        for bad in ("agpl", "gplv3", "gpl-3"):
            assert bad not in text, f"banned license reference {bad} in {py_file}"


def test_musetalk_echomimic_and_flashhead_loopback_contracts():
    mt = MuseTalkWorker(weights_loaded=False)
    assert mt.health()["face_detector"] == "mediapipe_face_mesh"
    mt_res = mt.synthesize_video(
        avatar_profile_id="av_1",
        base_video_url="s3://studio/avatars/base.mp4",
        audio_url="s3://studio/audio/intro.wav",
    )
    assert mt_res["mode"] == "loopback_contract"
    assert mt_res["ai_watermark_applied"] is True
    assert mt_res["av_sync_offset_ms"] <= 80

    em = EchoMimicV2Worker(weights_loaded=False)
    assert em.health()["pose_driver"] == "mediapipe_holistic"
    em_res = em.synthesize_portrait(
        avatar_profile_id="av_2",
        portrait_image_url="s3://studio/avatars/portrait.png",
        audio_url="s3://studio/audio/intro.wav",
    )
    assert em_res["mode"] == "loopback_contract"
    assert em_res["ai_watermark_applied"] is True

    rtc = FlashHeadRTCWorker(weights_loaded=False)
    assert rtc.health()["vad"] == "silero_vad"
    with pytest.raises(ValueError):
        rtc.negotiate_offer(session_id="rtc_1", sdp_offer="")
    sig = rtc.negotiate_offer(session_id="rtc_1", sdp_offer="v=0\r\n", barge_in_enabled=True)
    assert sig["barge_in_enabled"] is True
    assert "barge-in:1" in sig["sdp_answer"]
