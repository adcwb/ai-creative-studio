"""FastAPI microservice wrapper for SoulX-FlashHead WebRTC worker."""

from __future__ import annotations

from fastapi import FastAPI, HTTPException
from pydantic import BaseModel

from .engine import FlashHeadRTCWorker

app = FastAPI(title="Studio SoulX-FlashHead WebRTC Worker")
worker = FlashHeadRTCWorker(weights_loaded=False)


class WebRTCSignalRequest(BaseModel):
    session_id: str
    sdp_offer: str
    barge_in_enabled: bool = True


@app.get("/healthz")
def healthz() -> dict:
    return worker.health()


@app.post("/v1/webrtc/offer")
def offer(req: WebRTCSignalRequest) -> dict:
    try:
        return worker.negotiate_offer(
            session_id=req.session_id,
            sdp_offer=req.sdp_offer,
            barge_in_enabled=req.barge_in_enabled,
        )
    except ValueError as exc:
        raise HTTPException(status_code=400, detail=str(exc)) from exc
