"""FastAPI microservice wrapper for EchoMimicV2 worker."""

from __future__ import annotations

from fastapi import FastAPI, HTTPException
from pydantic import BaseModel

from .engine import EchoMimicV2Worker

app = FastAPI(title="Studio EchoMimicV2 Worker")
worker = EchoMimicV2Worker(weights_loaded=False)


class EchoMimicRequest(BaseModel):
    avatar_profile_id: str
    portrait_image_url: str
    audio_url: str
    fps: int = 25
    resolution: str = "1080p"


@app.get("/healthz")
def healthz() -> dict:
    return worker.health()


@app.post("/v1/synthesize")
def synthesize(req: EchoMimicRequest) -> dict:
    try:
        return worker.synthesize_portrait(
            avatar_profile_id=req.avatar_profile_id,
            portrait_image_url=req.portrait_image_url,
            audio_url=req.audio_url,
            fps=req.fps,
            resolution=req.resolution,
        )
    except ValueError as exc:
        raise HTTPException(status_code=400, detail=str(exc)) from exc
