"""Optional local speech inference for the HTTP gateway. Only loaded models are advertised."""
from __future__ import annotations

import base64
import io
import logging
import os
import shutil
from pathlib import Path
import subprocess
from tempfile import TemporaryDirectory
from threading import Lock
import wave


def load_speech_models() -> dict:
    models = {}
    if not shutil.which("ffmpeg"):
        logging.warning("Cannot load speech engines without FFmpeg")
        return models
    if os.getenv("STUDIO_FUNASR_DIR"):
        try:
            from funasr import AutoModel

            config = {}
            for field, env in (("model", "STUDIO_FUNASR_DIR"), ("vad_model", "STUDIO_VAD_DIR"),
                               ("punc_model", "STUDIO_PUNC_DIR"), ("spk_model", "STUDIO_SPEAKER_DIR")):
                if os.getenv(env):
                    config[field] = str(Path(os.environ[env]).resolve(strict=True))
            model = AutoModel(**config, disable_update=True)
            if not callable(getattr(model, "generate", None)):
                raise ValueError("Model does not support transcription")
            models["funasr"] = model
        except Exception:
            logging.exception("FunASR failed to load")
    if os.getenv("STUDIO_COSYVOICE_DIR"):
        try:
            from cosyvoice.cli.cosyvoice import AutoModel

            path = Path(os.environ["STUDIO_COSYVOICE_DIR"]).resolve(strict=True)
            model = AutoModel(model_dir=str(path))
            if not callable(getattr(model, "inference_zero_shot", None)) or not model.sample_rate:
                raise ValueError("Model does not support zero-shot synthesis")
            models["cosyvoice_2"] = model
        except Exception:
            logging.exception("CosyVoice failed to load")
    if os.getenv("STUDIO_AUDIOGEN_DIR"):
        try:
            from diffusers import StableAudioPipeline
            import torch

            path = Path(os.environ["STUDIO_AUDIOGEN_DIR"]).resolve(strict=True)
            device = "cuda" if torch.cuda.is_available() else "cpu"
            dtype = torch.float16 if device == "cuda" else torch.float32
            pipe = StableAudioPipeline.from_pretrained(str(path), torch_dtype=dtype).to(device)
            models["audio_gen"] = pipe
        except Exception:
            logging.exception("AudioGen (Stable Audio Open) failed to load")
    return models


def decode_media(source: str, target: Path) -> float:
    prefix, _, encoded = source.partition(",")
    if not prefix.startswith("data:") or not prefix.endswith(";base64") or len(encoded) > 90_000_000:
        raise ValueError("Expected uploaded audio or video")
    raw = base64.b64decode(encoded, validate=True)
    try:
        # MP4/M4A may store their sample index at EOF. The demuxer needs to seek back to audio data.
        if raw[4:8] == b"ftyp":
            media = target.with_suffix(".mp4")
            media.write_bytes(raw)
            source_args = ["-protocol_whitelist", "file", "-f", "mov", "-i", str(media)]
            raw = None
        else:
            source_args = ["-protocol_whitelist", "pipe", "-i", "pipe:0"]
        subprocess.run(
            ["ffmpeg", "-v", "error", "-nostdin", *source_args,
             "-vn", "-ac", "1", "-ar", "16000", "-c:a", "pcm_s16le", str(target)],
            input=raw, check=True, timeout=120, stderr=subprocess.PIPE,
        )
    except (subprocess.SubprocessError, OSError) as exc:
        raise ValueError("Cannot decode input audio") from exc
    with wave.open(str(target), "rb") as wav:
        if not wav.getnframes():
            raise ValueError("Empty audio")
        return wav.getnframes() / wav.getframerate()


def transcribe(model, wav: Path, payload: dict, seconds: float) -> list[dict]:
    diarize = bool(payload.get("diarization_enabled"))
    results = model.generate(input=str(wav), hotword=" ".join(payload.get("hotwords") or []),
                             return_spk_res=diarize, sentence_timestamp=True)
    if not isinstance(results, list):
        raise ValueError("Invalid recognition result")
    segments = []
    for result in results:
        for sentence in result.get("sentence_info") or [result]:
            text = sentence.get("text", "").strip()
            if not text:
                continue
            timestamps = sentence.get("timestamp") or []
            start = int(sentence.get("start", timestamps[0][0] if timestamps else 0))
            end = int(sentence.get("end", timestamps[-1][1] if timestamps else round(seconds * 1000)))
            if start < 0 or end <= start:
                raise ValueError("Invalid speech timing")
            speaker = sentence.get("spk")
            if diarize and speaker is None:
                raise ValueError("Speaker recognition requires a compatible speaker model")
            seg = {"id": f"seg_{len(segments)+1}", "text": text, "start_ms": start,
                   "end_ms": end, "speaker": f"说话人 {int(speaker)+1}" if diarize else ""}
            tokens = [c for c in text if c.isalnum()]
            if timestamps and len(tokens) == len(timestamps):
                seg["words"] = [{"word": ch, "start_ms": int(ts[0]), "end_ms": int(ts[1])}
                                for ch, ts in zip(tokens, timestamps)]
            segments.append(seg)
    return segments


class SpeechInference:
    def __init__(self, models: dict):
        self.models = models
        self.lock = Lock()

    def dispatch(self, engine: str, payload: dict) -> dict:
        model = self.models[engine]
        with self.lock, TemporaryDirectory() as folder:
            if engine == "audio_gen":
                prompt = str(payload.get("prompt", "")).strip()
                if not prompt:
                    raise ValueError("Prompt is required for audio generation")
                dur = float(payload.get("duration_sec") or 5.0)
                dur = max(2.0, min(30.0, dur))
                audio = model(prompt, audio_end_in_s=dur, num_inference_steps=50).audios[0]
                sr = int(getattr(model.vae, "sampling_rate", 44100))
                mono = audio.detach().cpu().float().clamp(-1, 1).mean(dim=0)
                out = io.BytesIO()
                with wave.open(out, "wb") as dest:
                    dest.setparams((1, 2, sr, 0, "NONE", "not compressed"))
                    dest.writeframes((mono * 32767).short().numpy().tobytes())
                return {"mode": "audio_gen_live", "mime_type": "audio/wav",
                        "audio_base64": base64.b64encode(out.getvalue()).decode("ascii")}
            wav = Path(folder) / "source.wav"
            field = "source_media_url" if engine == "funasr" else "reference_audio_url"
            seconds = decode_media(payload.get(field, ""), wav)
            if engine == "funasr":
                return {"mode": "funasr_live", "segments": transcribe(model, wav, payload, seconds)}
            if not 5 <= seconds <= 15:
                raise ValueError("Reference duration must be 5 to 15 seconds")
            prompt = payload.get("reference_transcript", "").strip()
            if not prompt and "funasr" in self.models:
                prompt = "".join(s["text"] for s in transcribe(self.models["funasr"], wav, {}, seconds))
            if not prompt:
                raise ValueError("A reference transcript or a working ASR model is required")
            speed = float(payload.get("speed") or 1)
            pause = int(payload.get("pause_ms") or 0)
            if not .5 <= speed <= 2 or not 0 <= pause <= 10000:
                raise ValueError("Invalid speed or pause")
            out = io.BytesIO()
            with wave.open(out, "wb") as dest:
                dest.setparams((1, 2, model.sample_rate, 0, "NONE", "not compressed"))
                for part in model.inference_zero_shot(payload["text"], prompt, str(wav), stream=False, speed=speed):
                    samples = part["tts_speech"].detach().cpu().flatten().clamp(-1, 1)
                    dest.writeframes((samples * 32767).short().numpy().tobytes())
                if not dest.getnframes():
                    raise ValueError("Empty synthesized audio")
                dest.writeframes(bytes(2 * (pause * model.sample_rate // 1000)))
            return {"mode": "cosyvoice_live", "mime_type": "audio/wav",
                    "audio_base64": base64.b64encode(out.getvalue()).decode("ascii")}
