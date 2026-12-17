#!/usr/bin/env python3
"""Generates plugins-manifest.json consumed by V4War's PluginUpdateChecker."""
import hashlib
import json
import sys
from pathlib import Path


def _sha256_file(path: Path) -> str:
    h = hashlib.sha256()
    with path.open("rb") as f:
        for chunk in iter(lambda: f.read(262144), b""):
            h.update(chunk)
    return h.hexdigest()


def main() -> None:
    version = sys.argv[1]
    tag = sys.argv[2]
    repo = sys.argv[3]
    dist_dir = Path("dist")
    catalog = json.loads(Path("plugins.json").read_text(encoding="utf-8"))

    manifest = {
        "schema": 1,
        "version": version,
        "tag": tag,
        "plugins": {},
    }
    for entry in catalog["plugins"]:
        pid = entry["id"]
        apk_name = f"v4war-plugin-{pid}-{version}.apk"
        apk_path = dist_dir / apk_name
        if apk_path.is_file():
            manifest["plugins"][pid] = {
                "package": entry["package"],
                "version": version,
                "versionCode": catalog["versionCode"],
                "downloadUrl": f"https://github.com/{repo}/releases/download/{tag}/{apk_name}",
                "size": apk_path.stat().st_size,
                "sha256": _sha256_file(apk_path),
            }

    out = dist_dir / "plugins-manifest.json"
    out.write_text(json.dumps(manifest, indent=2) + "\n", encoding="utf-8")
    print(f"Wrote {out} with {len(manifest['plugins'])} plugin(s)")


if __name__ == "__main__":
    main()
