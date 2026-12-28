#!/usr/bin/env python3
"""
Puts the desktop shell and the xkl-ws it ships with into the archive that a release offers.

    python3 scripts/package-desktop.py --name windows-x64 --version v0.1.0 --binary mxklab.exe

xkl-ws is not built here: the archive for --name is taken from the xkl-ws release named in
desktop/packaging/xkl-ws.version and checked against desktop/packaging/xkl-ws.sha256. It goes where
the shell looks for it (desktop/sidecar/find.go). The macOS bundle is assembled only on a Mac.
"""
import argparse, hashlib, pathlib, plistlib, shutil, subprocess, sys, tarfile, tempfile, zipfile

ROOT = pathlib.Path(__file__).resolve().parent.parent
PACKAGING = ROOT / "desktop" / "packaging"
XKL_WS_RELEASES = "https://github.com/speech-coder/xkl-ws/releases/download"
NOTICES = ("LICENSE", "THIRD_PARTY_NOTICES.md")


def fetch(version, name, to):
    """Downloads one file of the xkl-ws release and checks it is the one pinned here."""
    pinned = {line.split()[1]: line.split()[0] for line in (PACKAGING / "xkl-ws.sha256").read_text().splitlines()}
    if name not in pinned:
        sys.exit(f"{name} has no checksum in desktop/packaging/xkl-ws.sha256")
    path = to / name
    subprocess.run(["curl", "-fsSL", "--retry", "3", "-o", str(path), f"{XKL_WS_RELEASES}/{version}/{name}"], check=True)
    got = hashlib.sha256(path.read_bytes()).hexdigest()
    if got != pinned[name]:
        sys.exit(f"{name}: checksum {got}, expected {pinned[name]}")
    return path


def unpack(archive, to):
    if archive.suffix == ".zip":
        with zipfile.ZipFile(archive) as z:
            z.extractall(to)
    else:
        with tarfile.open(archive) as t:
            t.extractall(to, filter="data")


def bundle(stage, binary, version):
    """mxklab.app, around the shell and the xkl-ws unpacked in stage."""
    contents = stage / "mxklab.app" / "Contents"
    (contents / "MacOS").mkdir(parents=True)
    (contents / "Resources").mkdir()
    shutil.copy2(binary, contents / "MacOS" / "mxklab")
    (contents / "MacOS" / "mxklab").chmod(0o755)
    shutil.move(stage / "xkl-ws", contents / "Resources" / "xkl-ws")
    for file in NOTICES:
        shutil.copy2(ROOT / file, contents / "Resources")

    icons = stage / "mxklab.iconset"
    icons.mkdir()
    for size in (16, 32, 128, 256, 512):
        for scale in (1, 2):
            px = str(size * scale)
            out = icons / f"icon_{size}x{size}{'@2x' if scale == 2 else ''}.png"
            subprocess.run(["sips", "-z", px, px, str(PACKAGING / "mxklab.png"), "--out", str(out)],
                           check=True, capture_output=True)
    subprocess.run(["iconutil", "-c", "icns", str(icons), "-o", str(contents / "Resources" / "mxklab.icns")], check=True)
    shutil.rmtree(icons)

    number = version.lstrip("v").split("-")[0] if version.startswith("v") else "0.0.0"
    with open(contents / "Info.plist", "wb") as f:
        plistlib.dump({
            "CFBundleExecutable": "mxklab", "CFBundleIdentifier": "org.wails.mxklab", "CFBundleName": "mxklab",
            "CFBundlePackageType": "APPL", "CFBundleIconFile": "mxklab", "CFBundleShortVersionString": number,
            "CFBundleVersion": number, "LSMinimumSystemVersion": "15.0", "NSHighResolutionCapable": True,
        }, f)
    # Ad-hoc signatures: not a developer's, so macOS still warns, but it runs a bundle only if it is whole.
    for code in (contents / "Resources" / "xkl-ws" / "xkl-ws", stage / "mxklab.app"):
        subprocess.run(["codesign", "--force", "--sign", "-", str(code)], check=True)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--name", required=True, choices=("windows-x64", "macos-arm64", "macos-x64"))
    parser.add_argument("--version", required=True)
    parser.add_argument("--binary", required=True, type=pathlib.Path, help="the built desktop shell")
    parser.add_argument("--out", default="dist", type=pathlib.Path)
    args = parser.parse_args()
    windows = args.name.startswith("windows")
    ws = (PACKAGING / "xkl-ws.version").read_text().strip()

    args.out.mkdir(parents=True, exist_ok=True)
    made = args.out.resolve() / f"mxklab-{args.version}-{args.name}.zip"
    with tempfile.TemporaryDirectory() as tmp:
        tmp = pathlib.Path(tmp)
        stage = tmp / "mxklab"
        stage.mkdir()
        unpack(fetch(ws, f"xkl-ws-{ws}-{args.name}.{'zip' if windows else 'tar.gz'}", tmp), stage)
        shutil.copy2(ROOT / "docs" / "install.md", stage / "README.md")
        if windows:
            shutil.copy2(args.binary, stage / "mxklab.exe")
            for file in NOTICES:
                shutil.copy2(ROOT / file, stage)
            shutil.make_archive(str(made.with_suffix("")), "zip", tmp, "mxklab")
        else:
            bundle(stage, args.binary, args.version)
            # ditto keeps the permissions and links a bundle needs.
            subprocess.run(["ditto", "-c", "-k", "--keepParent", str(stage), str(made)], check=True)
    print(made)


if __name__ == "__main__":
    main()
