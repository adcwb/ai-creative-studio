"""FastAPI gateway server exposing health, heartbeat telemetry, and engine dispatch."""

from __future__ import annotations

from fastapi import FastAPI, HTTPException
from pydantic import BaseModel

from .gateway import WorkerGateway

app = FastAPI(title="Studio Unified GPU Worker Gateway")
gateway = WorkerGateway(weights_loaded=False)


class DispatchRequest(BaseModel):
    engine: str
    payload: dict


@app.get("/healthz")
def healthz() -> dict:
    return gateway.heartbeat_payload()


@app.post("/v1/tasks/dispatch")
def dispatch_task(req: DispatchRequest) -> dict:
    try:
        return gateway.dispatch(req.engine, req.payload)
    except (ValueError, TypeError) as exc:
        raise HTTPException(status_code=400, detail=str(exc)) from exc
