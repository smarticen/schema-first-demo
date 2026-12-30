"""Fast checks that require no model files or network access."""

import base64
import hashlib
import io
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import numpy as np
from PIL import Image

import server
import weights


class TestContract(unittest.TestCase):
    def test_export_identity(self):
        with tempfile.TemporaryDirectory() as root:
            directory = Path(root)
            manifest = directory / "SHA256SUMS"

            def stage(version):
                lines = []
                for name in weights.REFERENCE:
                    data = (version + name).encode()
                    (directory / name).write_bytes(data)
                    lines.append(f"{hashlib.sha256(data).hexdigest()}  {name}")
                manifest.write_text("\n".join(lines), encoding="utf-8")
                return weights.verify(directory, manifest)

            first, second = stage("a"), stage("b")
            self.assertNotEqual(first, second)
            (directory / weights.VOCAB).write_bytes(b"other")
            with self.assertRaises(ValueError):
                weights.verify(directory, manifest)
            with self.assertRaises(ValueError):
                weights.verify(directory, None)

    def test_only_in_memory_frames(self):
        raw = io.BytesIO()
        Image.new("RGBA", (24, 8), "red").save(raw, format="PNG")
        frame = server.picture(server.FRAME_PREFIX + base64.b64encode(raw.getvalue()).decode())
        self.assertEqual(frame.size, (224, 224))
        self.assertEqual(frame.getpixel((0, 0)), (255, 255, 255))
        self.assertEqual(frame.getpixel((112, 112)), (255, 0, 0))
        for bad in ("https://example.com/frame.png", "file:///frame.png", server.FRAME_PREFIX + "!"):
            with self.assertRaises(ValueError):
                server.picture(bad)

    def test_only_identical_frames_within_one_request_are_reused(self):
        class Probe(server.Encoder):
            def __init__(self):
                self.seen = []

            def encode_image(self, frame):
                self.seen.append(frame)
                return np.eye(2, 512, dtype=np.float32)[int(frame == "b")]

            def encode_text(self, text):
                return np.eye(3, 512, dtype=np.float32)[2]

        encoder = Probe()
        with patch.object(server, "picture", lambda x: x):
            vectors = encoder.embed([("", ["a", "b", "a"]), ("one", ["b"]), ("", ["b"])])
            self.assertEqual(encoder.seen, ["a", "b"])
            np.testing.assert_allclose(vectors[0][:3], np.array([2, 1, 0]) / np.sqrt(5))
            np.testing.assert_allclose(vectors[1][:3], np.array([0, 3, 1]) / np.sqrt(10))
            np.testing.assert_array_equal(vectors[2][:3], [0, 1, 0])
            encoder.embed([("", ["a"])])
            self.assertEqual(encoder.seen, ["a", "b", "a"])

    def test_request_and_output_validation(self):
        payload = {"model": "local", "inputs": [{"text": "图文联合查询"}]}
        body = json.dumps(payload).encode()
        self.assertEqual(server.inputs_for(body, "local"), [("图文联合查询", [])])
        with self.assertRaises(ValueError):
            server.inputs_for(body, "unrecognized")
        for inputs in ([], [{}], [None], [{"text": "x"}] * 9, [{"images": [""] * 25}], [{"images": [{}]}]):
            payload["inputs"] = inputs
            with self.assertRaises(ValueError):
                server.inputs_for(json.dumps(payload).encode(), "local")
        for vector in (np.zeros(512), np.ones(511), np.full(512, np.nan)):
            with self.assertRaises(ValueError):
                server.normalize(vector)


if __name__ == "__main__":
    unittest.main()
