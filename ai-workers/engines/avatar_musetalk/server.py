"""FastAPI microservice wrapper for MuseTalk 1.5 worker."""

from __future__ import annotations

from fastapi import FastAPI, HTTPException
from pydantic import BaseModel

from .engine import MuseTalkWorker

app = FastAPI(title="Studio MuseTalk 1.5 Worker")
worker = MuseTalkWorker(weights_loaded=False)


class MuseTalkRequest(BaseModel):
    avatar_profile_id: str
    base_video_url: str
    audio_url: str
    fps: int = 25
    resolution: str = "1080p"


@app.get("/healthz")
def healthz() -> dict:
    return worker.health()


@app.post("/v1/synthesize")
def synthesize(req: MuseTalkRequest) -> dict:
    try:
        return worker.synthesize_video(
            avatar_profile_id=req.avatar_profile_id,
            base_video_url=req.base_video_url,
            audio_url=req.audio_url,
            fps=req.fps,
            resolution=req.resolution,
        )
    except ValueError as exc:
        raise HTTPException(status_code=400, detail=str(exc)) from exc
