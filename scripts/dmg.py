"""Build and mount-test the drag-to-Applications image without Finder automation."""

import json
import os
import subprocess
import tempfile
from pathlib import Path

import dmgbuild
from ds_store import DSStore

name = "DeClaude Science"
app = name + ".app"
version = json.loads(Path("npm/package.json").read_text())["version"]
destination = Path(f"dist/DeClaude-Science-{version}-darwin-arm64.dmg")
icon = Path("dist", app, "Contents/Resources/DeClaude.icns")
positions = {app: (160, 110), "Applications": (480, 110)}
settings = {
    "format": "UDZO",
    "files": [str(Path("dist", app))],
    "symlinks": {"Applications": "/Applications"},
    "icon": str(icon),
    "background": "builtin-arrow",
    "window_rect": ((150, 150), (640, 240)),
    "icon_locations": positions,
    "icon_size": 112,
    "text_size": 14,
}


def run(*args):
    return subprocess.check_output(args, text=True).strip()


with tempfile.TemporaryDirectory(dir="dist") as tmp:
    image = Path(tmp, destination.name)
    mount = Path(tmp, "mounted").resolve()
    dmgbuild.build_dmg(str(image), name, settings=settings)
    run("hdiutil", "verify", image)
    run("hdiutil", "attach", "-readonly", "-nobrowse", "-mountpoint", mount, image)
    try:
        assert os.readlink(mount / "Applications") == "/Applications"
        assert (mount / ".VolumeIcon.icns").read_bytes() == icon.read_bytes()
        assert (mount / ".background.tiff").stat().st_size > 0
        with DSStore.open(str(mount / ".DS_Store"), "r") as store:
            assert store["."]["icvp"]["backgroundType"] == 2
            for item, position in positions.items():
                assert store[item]["Iloc"] == position
        # Copy out just like a drag into a writable Applications folder.
        installed = Path(tmp, "Applications", app)
        run("ditto", mount / app, installed)
        run("codesign", "--verify", "--deep", "--strict", installed)
        assert run(installed / "Contents/MacOS" / name, "--version") == f"{name} v{version}"
    finally:
        run("hdiutil", "detach", mount)
    image.replace(destination)
    print("DMG layout, Applications link, copied app and signature OK:", destination)
