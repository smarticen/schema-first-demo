"""Verify an operator-provided, local Chinese-CLIP ViT-B/16 ONNX export."""

import argparse
import hashlib
from pathlib import Path


IMAGE = "vit-b-16.img.fp32.onnx"
TEXT = "vit-b-16.txt.fp32.onnx"
VOCAB = "vocab.txt"
# Public hashes for the reference export. No model or vocabulary is bundled,
# fetched at startup, or taken from a search request.
REFERENCE = {
    IMAGE: "2fa65b2a5e3f5c7c16a26a88d361f7ae42545e233cf53121c1bc81a1055b301f",
    TEXT: "f466b51afffbc8a5677deb7013b512179b13494f0d595b17f519e87fa690ef3d",
    VOCAB: "45bbac6b341c319adc98a532532882e91a9cefc0329aa57bac9ae761c27b291c",
}


def options(parser: argparse.ArgumentParser) -> None:
    parser.add_argument("--weights", type=Path, default=Path("weights"))
    parser.add_argument("--manifest", type=Path, help="Trusted SHA256SUMS for a separate, authorized export")


def verify(directory: Path, manifest: Path | None) -> str:
    expected = REFERENCE
    if manifest is not None:
        expected = {}
        for line in manifest.read_text(encoding="utf-8").splitlines():
            digest, name = line.split()
            if name in expected or name not in REFERENCE:
                raise ValueError("Unexpected weights manifest entry")
            expected[name] = digest
    identity = hashlib.sha256()
    for name in REFERENCE:
        with (directory / name).open("rb") as source:
            actual = hashlib.file_digest(source, "sha256").hexdigest()
        if actual != expected.get(name):
            raise ValueError(f"Missing or invalid checksum for {name}")
        identity.update(bytes.fromhex(actual))
    # Embeddings from different exports must never be reused together.
    return f"cn-clip-b16-v1-{identity.hexdigest()[:24]}"


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    options(parser)
    args = parser.parse_args()
    print(verify(args.weights, args.manifest))
