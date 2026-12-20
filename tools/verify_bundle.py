#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
"""Compare the embedded files with the exact published tarball without executing it."""
import argparse
from hashlib import sha256
from io import BytesIO
import json
from pathlib import Path
import tarfile
from urllib.request import urlopen

ROOT = Path(__file__).resolve().parents[1]


def require(ok, reason):
    if not ok:
        raise ValueError(reason)


def check(archive):
    lock = json.loads((ROOT / "testdata/source.json").read_bytes())
    if archive:
        raw = archive.read_bytes()
    else:
        url = lock["url"]
        require(url.startswith("https://registry.npmjs.org/fullbleed/-/fullbleed-"), "registry")
        with urlopen(url, timeout=60) as stream:
            raw = stream.read(16_000_000)
    require(sha256(raw).hexdigest() == lock["sha256"], "package digest")
    with tarfile.open(fileobj=BytesIO(raw), mode="r:gz") as tar:
        meta = json.load(tar.extractfile("package/package.json"))
        require(meta["name"] + "@" + meta["version"] == lock["package"], "package")
        require(meta["fullbleed"]["engineVersion"] == lock["engine"], "engine")
        for target, item in lock["files"].items():
            path = (ROOT / target).resolve(strict=True)
            require(path.is_relative_to(ROOT), "path outside source")
            blob = tar.extractfile("package/" + item["source"]).read()
            require(sha256(blob).hexdigest() == item["sha256"], target)
            require(path.read_bytes() == blob, target)
    print(f"Verified {len(lock['files'])} files from {lock['package']}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--archive", type=Path, help="Use a previously downloaded npm tarball")
    check(parser.parse_args().archive)
