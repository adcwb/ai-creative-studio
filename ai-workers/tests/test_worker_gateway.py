import pytest

from worker_gateway import WorkerGateway


def test_worker_gateway_heartbeat_and_dispatch():
    gw = WorkerGateway(node_code="gpu-node-a", weights_loaded=False)
    hb = gw.heartbeat_payload(active_leases=2)
    assert hb["node_code"] == "gpu-node-a"
    assert hb["active_leases"] == 2
    assert hb["supported_engines"] == []
    assert hb["status"] == "unavailable"
    assert set(hb["contract_engines"]) == {
        "cosyvoice_2",
        "funasr",
        "musetalk_1_5",
        "echomimic_v2",
        "flashhead_rtc",
    }

    tts = gw.dispatch("cosyvoice_2", {"text": "统一网关测试"})
    assert tts["mime_type"] == "audio/wav"

    rtc = gw.dispatch("flashhead_rtc", {"session_id": "rtc_gw", "sdp_offer": "v=0\r\n"})
    assert rtc["vad"] == "silero_vad"

    with pytest.raises(ValueError):
        gw.dispatch("unknown_engine", {})
