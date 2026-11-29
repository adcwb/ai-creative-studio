"""Lightweight HTTP server for the FunASR transcription worker node."""

from __future__ import annotations

import json
from http.server import BaseHTTPRequestHandler, HTTPServer

from .engine import FunASRWorker


def make_handler(worker: FunASRWorker):
    class Handler(BaseHTTPRequestHandler):
        def _send_json(self, code: int, payload: dict) -> None:
            raw = json.dumps(payload, ensure_ascii=False).encode("utf-8")
            self.send_response(code)
            self.send_header("Content-Type", "application/json; charset=utf-8")
            self.send_header("Content-Length", str(len(raw)))
            self.end_headers()
            self.wfile.write(raw)

        def do_GET(self) -> None:  # noqa: N802
            if self.path == "/healthz":
                self._send_json(200, worker.health())
            else:
                self._send_json(404, {"error": "not_found"})

        def do_POST(self) -> None:  # noqa: N802
            length = int(self.headers.get("Content-Length", "0"))
            body = json.loads(self.rfile.read(length) or b"{}")
            try:
                if self.path == "/v1/asr/transcribe":
                    res = worker.transcribe(
                        source_media_url=str(body.get("source_media_url", "")),
                        language=str(body.get("language", "zh-CN")),
                        hotwords=list(body.get("hotwords") or []),
                        diarization_enabled=bool(body.get("diarization_enabled", True)),
                        hint_text=body.get("hint_text"),
                    )
                    self._send_json(200, res)
                else:
                    self._send_json(404, {"error": "not_found"})
            except ValueError as exc:
                self._send_json(400, {"error": str(exc)})

    return Handler


def run_server(host: str = "127.0.0.1", port: int = 9102) -> None:
    worker = FunASRWorker(weights_loaded=False)
    HTTPServer((host, port), make_handler(worker)).serve_forever()
