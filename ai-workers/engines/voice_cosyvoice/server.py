"""Lightweight HTTP server for the CosyVoice 2/3 worker node (stdlib WSGI/HTTP compatible)."""

from __future__ import annotations

import json
from http.server import BaseHTTPRequestHandler, HTTPServer

from .engine import CosyVoiceWorker


def make_handler(worker: CosyVoiceWorker):
    class Handler(BaseHTTPRequestHandler):
        def _send_json(self, code: int, payload: dict) -> None:
            raw = json.dumps(payload).encode("utf-8")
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
                if self.path == "/v1/tts/clone":
                    worker.validate_clone_reference(
                        float(body.get("reference_duration_sec", 0)),
                        str(body.get("reference_audio_url", "")),
                    )
                    self._send_json(200, {"accepted": True, "engine": "cosyvoice_2"})
                elif self.path == "/v1/tts/synthesize":
                    res = worker.synthesize(
                        text=str(body.get("text", "")),
                        voice_id=str(body.get("voice_id", "")),
                        speed=float(body.get("speed", 1.0)),
                    )
                    self._send_json(200, res.to_payload())
                else:
                    self._send_json(404, {"error": "not_found"})
            except ValueError as exc:
                self._send_json(400, {"error": str(exc)})

    return Handler


def run_server(host: str = "127.0.0.1", port: int = 9101) -> None:
    worker = CosyVoiceWorker(weights_loaded=False)
    HTTPServer((host, port), make_handler(worker)).serve_forever()
