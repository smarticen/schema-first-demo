"""Local-only Chinese-CLIP service. No prompts or pixels are persisted."""

import argparse
import asyncio
import base64
import io
import json
from pathlib import Path

import numpy as np
import onnxruntime as ort
from PIL import Image, ImageOps
from starlette.applications import Starlette
from starlette.concurrency import run_in_threadpool
from starlette.requests import Request
from starlette.responses import JSONResponse
from starlette.routing import Route
from tokenizers import Tokenizer, models, normalizers, pre_tokenizers
import uvicorn

import weights


MEAN = np.array([0.48145466, 0.4578275, 0.40821073], dtype=np.float32)
STD = np.array([0.26862954, 0.26130258, 0.27577711], dtype=np.float32)
DIMENSIONS = 512
FRAME_PREFIX = "data:image/png;base64,"
MAX_BODY = 64 * 1024 * 1024
MAX_INPUTS = 8
MAX_FRAMES = 24


def picture(url: str) -> Image.Image:
    if not isinstance(url, str) or not url.startswith(FRAME_PREFIX):
        raise ValueError("Expected an in-memory PNG frame")
    raw = base64.b64decode(url[len(FRAME_PREFIX):], validate=True)
    with Image.open(io.BytesIO(raw), formats=["PNG"]) as src:
        if max(src.size) > 4096:
            raise ValueError("Frame too large")
        # Keep the edges of wide screenshots and composite transparent pixels.
        rgba = src.convert("RGBA")
        canvas = Image.new("RGB", rgba.size, "white")
        canvas.paste(rgba, mask=rgba.getchannel("A"))
        return ImageOps.pad(canvas, (224, 224), color="white")


def inputs_for(body: bytes, model_id: str) -> list[tuple[str, list[str]]]:
    data = json.loads(body)
    if not isinstance(data, dict) or data.get("model") != model_id:
        raise ValueError("Unrecognized model")
    items = data.get("inputs")
    if not isinstance(items, list) or not 1 <= len(items) <= MAX_INPUTS:
        raise ValueError("Invalid batch")
    result = []
    for item in items:
        if not isinstance(item, dict):
            raise ValueError("Invalid item")
        text, images = item.get("text", ""), item.get("images", [])
        if not isinstance(text, str) or not isinstance(images, list):
            raise ValueError("Invalid modalities")
        if (not text.strip() and not images) or len(images) > MAX_FRAMES:
            raise ValueError("No content or too many key frames")
        if not all(isinstance(frame, str) for frame in images):
            raise ValueError("Invalid frame")
        result.append((text[:1024].strip(), images))
    return result


def normalize(vector: np.ndarray) -> np.ndarray:
    norm = np.linalg.norm(vector)
    if not np.isfinite(norm) or norm <= 0 or vector.shape != (DIMENSIONS,):
        raise ValueError("Invalid model vector")
    return vector / norm


class Encoder:
    def __init__(self, path: Path, manifest: Path | None, threads: int):
        self.model_id = weights.verify(path, manifest)
        tokenizer = Tokenizer(models.WordPiece(path / weights.VOCAB, max_input_chars_per_word=100))
        tokenizer.normalizer = normalizers.BertNormalizer()
        tokenizer.pre_tokenizer = pre_tokenizers.BertPreTokenizer()
        self.tokenizer = tokenizer.compile()
        self.start = self.tokenizer.token_to_id("[CLS]")
        self.end = self.tokenizer.token_to_id("[SEP]")
        if self.start is None or self.end is None or self.tokenizer.token_to_id("[PAD]") != 0:
            raise ValueError("Incompatible WordPiece vocabulary")
        opts = ort.SessionOptions()
        opts.intra_op_num_threads = threads
        opts.inter_op_num_threads = 1
        opts.enable_cpu_mem_arena = False
        self.image = ort.InferenceSession(path / weights.IMAGE, opts, providers=["CPUExecutionProvider"])
        self.text = ort.InferenceSession(path / weights.TEXT, opts, providers=["CPUExecutionProvider"])
        # Exercise both projections before serving a health response.
        self.encode_image(Image.new("RGB", (224, 224), "white"))
        self.encode_text("图文检索")

    def encode_text(self, text: str) -> np.ndarray:
        # Chinese-CLIP accepts [CLS], up to 50 tokens, [SEP], then padding.
        ids = [self.start, *self.tokenizer.encode(text).ids[:50], self.end]
        batch = np.zeros((1, 52), dtype=np.int64)
        batch[0, :len(ids)] = ids
        return normalize(self.text.run(None, {"text": batch})[0][0])

    def encode_image(self, image: Image.Image) -> np.ndarray:
        pixels = (np.asarray(image, dtype=np.float32) / 255 - MEAN) / STD
        batch = np.ascontiguousarray(pixels.transpose((2, 0, 1))[None])
        return normalize(self.image.run(None, {"image": batch})[0][0])

    def embed(self, items: list[tuple[str, list[str]]]) -> list[list[float]]:
        # Raw and compiled observations can carry the same PNG bytes.
        # Reuse only exact input strings inside this one request. Keys
        # reference the existing payload, values are at most 8*24 vectors.
        encoded: dict[str, np.ndarray] = {}
        result = []
        for text, images in items:
            vector = self.encode_text(text) if text else None
            if images:
                for frame in images:
                    if frame not in encoded:
                        encoded[frame] = self.encode_image(picture(frame))
                # Re-expand the original sequence, including repetitions,
                # so each animation keeps its original frame weighting.
                frames = [encoded[frame] for frame in images]
                visual = normalize(np.mean(frames, axis=0))
                # Pool in the shared CLIP space. Weight the visual branch once
                # regardless of GIF duration, then retain the local context.
                vector = visual if vector is None else normalize(3 * visual + vector)
            result.append(vector.tolist())
        return result


def application(encoder: Encoder) -> Starlette:
    inference = asyncio.Lock()

    async def embed(request: Request) -> JSONResponse:
        async with inference:
            body = bytearray()
            async for part in request.stream():
                if len(body) + len(part) > MAX_BODY:
                    return JSONResponse({"error": "request too large"}, status_code=413)
                body.extend(part)
            try:
                batch = inputs_for(body, encoder.model_id)
                vectors = await run_in_threadpool(encoder.embed, batch)
            except (ValueError, OSError, Image.DecompressionBombError):
                return JSONResponse({"error": "invalid input"}, status_code=400)
            return JSONResponse({"vectors": vectors}, headers={"Cache-Control": "no-store"})

    async def health(request: Request) -> JSONResponse:
        return JSONResponse({"model": encoder.model_id, "dimensions": DIMENSIONS})

    return Starlette(routes=[Route("/embed", embed, methods=["POST"]), Route("/health", health)])


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    weights.options(parser)
    parser.add_argument("--threads", type=int, default=2)
    parser.add_argument("--port", type=int, default=8765)
    args = parser.parse_args()
    app = application(Encoder(args.weights, args.manifest, max(1, min(args.threads, 8))))
    uvicorn.run(app, host="127.0.0.1", port=args.port, access_log=False, limit_concurrency=8)
