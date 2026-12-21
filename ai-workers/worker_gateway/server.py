"""FastAPI gateway server exposing health, heartbeat telemetry, and engine dispatch."""

from __future__ import annotations

from fastapi import FastAPI, HTTPException
from pydantic import BaseModel

from .gateway import WorkerGateway
from .speech import SpeechInference, load_speech_models

app = FastAPI(title="Studio Unified GPU Worker Gateway")
gateway = WorkerGateway(weights_loaded=False)
speech = SpeechInference(load_speech_models())


class DispatchRequest(BaseModel):
    engine: str
    payload: dict


@app.get("/healthz")
def healthz() -> dict:
    report = gateway.heartbeat_payload()
    if speech.models:
        report.update(status="online", mode="live", supported_engines=list(speech.models))
        for engine in speech.models:
            report["engines"][engine].update(status="online", mode="live", weights_loaded=True)
    return report


@app.post("/v1/tasks/dispatch")
def dispatch_task(req: DispatchRequest) -> dict:
    try:
        if req.engine not in speech.models:
            raise HTTPException(status_code=503, detail="Inference engine not loaded")
        return speech.dispatch(req.engine, req.payload)
    except (ValueError, TypeError) as exc:
        raise HTTPException(status_code=400, detail=str(exc)) from exc
