# Building the mxklab desktop app: Windows, macOS and Linux

Plan for building alpha releases of the desktop app (Wails v3.1 shell, embedded SvelteKit SPA, the `xkl-ws`
C/C++ DSP service as a sidecar) on GitHub Actions, for testing with stakeholders.

Status: **plan, nothing built yet.** The first draft of this document was generic Wails guidance; this revision
checks it against the repository (2026-12-17). Statements marked *(unverified)* come from memory or
documentation and have not been tried here.

## 1. Decisions

| OS | Minimum | Architecture | Built on | Package |
|---|---|---|---|---|
| Windows | 11 | x64 | `windows-latest` | zip (installer later) |
| macOS | 15 (Sequoia) | arm64 | `macos-15` | `.app`, zipped |
| macOS | 15 (Sequoia) | x86_64 | `macos-15-intel` *(unverified label)* | `.app`, zipped |
| Linux | Ubuntu 26.04 | x64 | `ubuntu-latest` (the Go shell); the `.deb` is installed and self-checked in an `ubuntu:26.04` container | `.deb` (+ tarball) |

- **Both Mac architectures are needed.** The team's own Macs are Intel; Apple Silicon Macs can run the Intel build
  under Rosetta as a fallback. GitHub has announced an end date for Intel runners (about August 2027,
  *unverified*); after that the Intel build is made on an Intel Mac or cross-compiled.
- **macOS 15 as the minimum** matches the runner, so Homebrew's libraries (built for the runner's macOS) load on
  every supported Mac. Lowering it later means building the C++ dependencies from source with
  `MACOSX_DEPLOYMENT_TARGET`. Record the minimum in the bundle's `LSMinimumSystemVersion`.
- **Windows 11 only:** WebView2 ships with the OS, so no bootstrapper. Windows on ARM runs the x64 build under
  emulation; it is not tested.
- **Ubuntu 26.04 only:** xkl-ws is built in an `ubuntu:26.04` container (in its own repository's workflow), and the
  `.deb` is installed and self-checked in one, so the library versions (Drogon, Arrow, WebKitGTK, GStreamer)
  match what the tester has. Shared libraries are then declared as `.deb` dependencies and not bundled. The
  Workshop's Go shell itself needs no C toolchain on Linux (`purego`), so its job runs on the plain runner and
  only the packaging check uses the container (a `docker run` step), which avoids a bare image having no
  Node, bun or git before checkout.
- **Unsigned for the alpha, notarized before the preview release.** The Apple Developer subscription ($99/yr) is
  planned before the preview. Until then testers get a one-page install guide, `docs/install.md`: it does not exist
  yet; section 9 is its outline and step 5 of section 12 writes it.

### 1.1 What is built in GitHub Actions, and what is not

| Part | Where | When |
|---|---|---|
| Checks of `api/`, `desktop/`, `ui/` (vet, tests, `gofmt`, `go fix -diff`, vitest, eslint, svelte-check) | CI, one Linux job | every PR, tag and manual run |
| The SPA (`bun run build` in `ui/`), embedded in each shell | CI, inside each build leg | tags and manual runs |
| The desktop shell (Go): Windows x64, macOS arm64, macOS x86_64, Linux x64 | CI, four legs (macOS needs cgo, so on macOS runners) | tags and manual runs |
| **xkl-ws (C++)** on the same four targets | CI, **in the xkl-ws repository's own workflow**, published as release assets; the Workshop workflow downloads the pinned version and does not compile it | when xkl-ws is tagged |
| Packages: `.app` (zipped), Windows zip, Linux `.deb` and tarball | CI, in each leg, from the shell, xkl-ws and its libraries | tags and manual runs |
| macOS ad-hoc signature (later: Developer ID signing and notarization) | CI, on the macOS legs | tags and manual runs |
| Headless self-check of each package (sidecar, `/health`, one analysis) | CI, in each leg, after packaging | tags and manual runs |
| `SHA256SUMS` and the GitHub prerelease | CI, Linux release job | tags only |

Not built or done in CI:

- **Everyday development:** `./build.sh`, `./dev.sh` and local tests on WSL (Linux) stay as they are. Nobody needs a
  C++ toolchain locally; the xkl-ws binaries come from its releases.
- **The windowed self-check** (`desktop/check.sh`, which drives the real window and plays audio) stays local on
  Linux under WSLg. The runners have no usable display or audio device, so CI uses the headless self-check
  instead.
- **Looking at the app on real machines:** Windows 11, WSL Ubuntu, the two Intel Macs, and an M Mac if a tester has
  one. CI proves the package starts and analyses; only a person checks that it looks right and plays sound.
- **Writing `docs/install.md`, tagging, and approving the release** are done by you. The Apple Developer
  enrolment and certificate are yours too; CI only holds them as secrets once they exist.

## 2. What the draft assumed that this repo does not have

- **No `wails3 build`, no Taskfile.** The shell is built by `desktop/build.sh`: `bun run build` in `ui/`, copy to
  `desktop/web/`, then `go build -tags desktop,purego`. The workflow calls that sequence, with bun, not
  `npm ci` in `frontend/`.
- **Separate Go modules** (`api/`, `desktop/`): tests run per module, and the desktop's with `-tags desktop,purego`
  on Linux.
- **Private modules:** `tiny-auth-lib` (and `xkl-ws`, a separate repo) cannot be fetched with the default
  `GITHUB_TOKEN`. The workflow needs a token or deploy key and `GOPRIVATE=github.com/speech-coder/*`.
- **The shell does not compile for Windows or macOS today** (checked by cross-compiling):
  - `desktop/sidecar/sidecar.go` uses `syscall.Kill` and `Setpgid`, and `sidecar/linux.go` and
    `sidecar/other.go` both declare `start`.
  - Wails refuses to build for macOS without cgo, so "cross-compile darwin from Linux" does not work. Windows
    cross-compiles (no cgo) once the sidecar is fixed.
- **The sidecar is looked up at `$HOME/xkl-ws/build/xkl-ws`** (or `WS_DIR`). A release needs it next to the
  executable, and Windows has no `HOME`.
- **No `--version` flag** existed, so the draft's smoke test could not run (done, W135).
- **Orphaned sidecar:** on a hard kill, macOS and Windows leave xkl-ws running (Linux has `Pdeathsig`). Acceptable
  for an alpha; Windows wants a job object.
- **Windows GUI builds have no terminal**, so `/__shell/log` (warnings and errors to the console) has nowhere to
  go. Build with `-ldflags "-H windowsgui"`. Done (W136): the shell joins the terminal that started it, and otherwise
  writes `mxklab.log` in the data folder.

## 3. xkl-ws: build it once, in its own repository

xkl-ws is C++17 with Drogon, yaml-cpp, libcurl, OpenSSL and Apache Arrow (`find_package(Arrow REQUIRED)`), plus the
legacy C from xkl. Building it in every Workshop run would add a long, fragile C++ build to each release.

- **xkl-ws gets its own workflow** that, on its own tags, builds the service on the four targets above and publishes
  `xkl-ws-<version>-<os>-<arch>` as release assets. The Workshop repository pins the version it bundles
  (a one-line `XKL_WS_VERSION` file) and downloads it.
- **Per OS:**
  - Linux: apt (`libdrogon-dev`, `libyaml-cpp-dev`, `libcurl4-openssl-dev`, Arrow from Apache's apt repo), in
    the 26.04 container.
  - macOS: Homebrew (`drogon`, `yaml-cpp`, `apache-arrow`), then bundle the dylibs next to the binary and fix
    their install names (`dylibbundler` or `install_name_tool`). Two legs, as above.
  - Windows: vcpkg (`drogon`, `arrow`, `yaml-cpp`, `curl`, `openssl`), static triplet if it can be had, otherwise DLLs
    next to the exe. Arrow and Drogon are slow to build: use vcpkg's binary cache. **Whether the legacy C
    compiles with MSVC is not known**; MinGW or clang-cl are the fallbacks.
- **Spike first, timeboxed**, in order macOS, Windows. Ask whether the desktop build needs Arrow at all: dropping it
  would remove most of the pain on Windows. Check the licences of what is bundled (Drogon MIT, Arrow Apache-2.0,
  OpenSSL, curl) and ship a NOTICE file.
- The service is run on loopback only and refuses to run if it listens elsewhere (`sidecar.RequireLoopbackOnly`);
  the bundled build must keep that, and a test on each OS should assert it.

## 4. Test layers (corrected)

1. **Linux gate**, on every PR, cheap: `go vet`, `go test` (api, and desktop with the tags), `go fix -diff`,
   `gofmt -l`, and in `ui/` `bun run test`, `bun run lint`, svelte-check. (Svelte-check currently reports 6 known
   errors; the gate must compare to that baseline until they are fixed.)
2. **Compile checks:** `GOOS=windows go build` from Linux is valid once the sidecar is split by build tag. **macOS
   cannot be checked from Linux** (cgo): run `go vet` and the build on the macOS runners instead.
3. **Per-OS tests inside each build leg**, before the build. Expect a triage the first time: several desktop tests
   assume Linux and `python3` (`exposure_test.go`, `freeport_linux_test.go`). Skip them by build tag with a
   reason, not by deleting them. `-race` needs cgo (gcc on Windows) and is worth keeping on Linux only.
4. **Smoke test of the produced bundle, on every leg.** A `--version` flag proves little. Add a headless
   self-check mode: start the sidecar and the orchestrator from the bundle's own layout, check `/health`,
   run one analysis on a bundled sample, and exit non-zero on failure. `desktop/check.sh` already drives the real
   window on Linux; this headless mode is the part that can run on all four legs. It is also the only automatic
   check of the arm64 macOS build.

A platform's package is uploaded only if that platform's tests and smoke test passed.

## 5. Triggers and branches

- `main` is the only long-lived branch; work lands by PR (as now). Releases are **annotated tags**:
  `v0.1.0-alpha.1`, published as a **prerelease**.
- **PRs run the Linux gate only.** The macOS legs cost about ten times Linux minutes while the repository is
  private, and the xkl-ws builds are heavy.
- **Tags and `workflow_dispatch`** run the full matrix; a dispatch uploads artifacts (kept 14 days) without
  publishing a release.
- Stamp the version from the tag: `-ldflags "-X main.version=$GITHUB_REF_NAME"` (the variable must exist in
  `main`).
- Pin actions by commit SHA where practical. Scope `contents: write` to the release job only.

## 6. Workflow sketch (to be written against the real build; not run)

```yaml
name: Release
on:
  pull_request:            # Linux gate only: the build job is skipped
  push:
    tags: ['v*']
  workflow_dispatch:

permissions:
  contents: read

jobs:
  gate:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with: { go-version-file: desktop/go.mod }
      - uses: oven-sh/setup-bun@v2
        with:
          bun-version-file: ui/package.json
      - name: Private modules
        run: |
          git config --global url."https://x-access-token:${{ secrets.GO_PRIVATE_TOKEN }}@github.com/".insteadOf "https://github.com/"
          echo "GOPRIVATE=github.com/speech-coder/*" >> "$GITHUB_ENV"
      - run: cd api && go vet ./... && go test ./... && test -z "$(gofmt -l .)" && go fix -diff ./...
      - run: cd desktop && go vet -tags desktop,purego ./... && go test -tags desktop,purego ./...
      - run: cd ui && bun install --frozen-lockfile && bun run test && bun run lint
      - name: svelte-check against its baseline
        run: |
          cd ui && bun run check 2>&1 | tee /tmp/check.txt || true
          # Fails if the error count differs from the recorded baseline (6 today, in one file the
          # step reads); lower the number when errors are fixed, never raise it quietly.
          scripts/check-baseline.sh /tmp/check.txt   # to be written in step 4 of section 12

  build:
    if: github.event_name != 'pull_request'
    needs: gate
    strategy:
      fail-fast: false
      matrix:
        include:
          - { name: windows-x64,  os: windows-latest }
          - { name: macos-arm64,  os: macos-15 }
          - { name: macos-x64,    os: macos-15-intel }
          - { name: linux-x64,    os: ubuntu-latest }
    runs-on: ${{ matrix.os }}
    steps:
      - uses: actions/checkout@v4
      # setup Go, bun, private-module token as above
      # download xkl-ws $(cat XKL_WS_VERSION) for this leg from its release. It is a private repository:
      # the default GITHUB_TOKEN cannot read it, so the step uses a token that can (a fine-grained,
      # read-only token on xkl-ws, kept as the secret XKL_WS_TOKEN):
      #   env: { GH_TOKEN: "${{ secrets.XKL_WS_TOKEN }}" }
      #   run: gh release download "$(cat XKL_WS_VERSION)" --repo speech-coder/xkl-ws --pattern "xkl-ws-*-<os>-<arch>*" --dir xkl-ws
      # per-OS tests, then ui build, go build (CGO_ENABLED=1 on macOS; -H windowsgui on Windows)
      # assemble the package (section 7), headless self-check against the assembled package
      # (Linux: the .deb is installed and the self-check run in `docker run ubuntu:26.04`)
      - uses: actions/upload-artifact@v4
        with: { name: mxklab-${{ matrix.name }}, path: dist/*, retention-days: 14 }

  release:
    if: startsWith(github.ref, 'refs/tags/v')
    needs: build
    runs-on: ubuntu-latest
    permissions: { contents: write }
    steps:
      - uses: actions/download-artifact@v4
        with: { path: dist, merge-multiple: true }
      - run: cd dist && sha256sum * > SHA256SUMS
      - uses: softprops/action-gh-release@v2
        with:
          prerelease: true
          generate_release_notes: true
          files: dist/*
```

Checksums on macOS use `shasum -a 256`, not
`sha256sum`; computing them in the release job (Linux) avoids that.

## 7. Packaging

- **macOS:** `desktop/` has no bundle tooling, so a script assembles `mxklab.app`: `Contents/MacOS/mxklab`,
  `Contents/MacOS/xkl-ws` with its dylibs, `Info.plist` (identifier, version, `LSMinimumSystemVersion` 15.0),
  and an icon from `desktop/packaging/mxklab.svg`. arm64 code must carry a signature to run, and an unsigned
  *downloaded* app is what Gatekeeper blocks (the install guide's override covers that). Go's linker adds an
  ad-hoc signature to its own binary, but editing the dylibs' install names invalidates theirs, so the release
  **re-signs the whole bundle ad hoc** (`codesign --force --deep -s -`) after assembling it: a bundle with a
  broken signature is killed at launch, which the override does not fix. Zip with `ditto -c -k --keepParent`, because
  upload-artifact on a bare `.app` loses permissions.
- **Windows:** a folder with `mxklab.exe`, `xkl-ws.exe` and its DLLs, zipped. An installer (NSIS) after the alpha.
  The app's data folder is under the user's profile; `HOME` is replaced by `os.UserHomeDir`.
- **Linux:** a `.deb` that depends on the WebKitGTK and GStreamer packages Ubuntu 26.04 provides, installs to
  `/opt/mxklab` or `/usr/lib/mxklab`, adds the `.desktop` file already in `desktop/packaging/`, and a plain tarball
  as a fallback. The purego build loads **GTK 4 and WebKitGTK 6.0** at run time (`libgtk-4-1`,
  `libwebkitgtk-6.0-4`, recorded in `desktop/README.md`, with the Ubuntu 26.04 check), so those are the `.deb`'s
  dependencies, not WebKitGTK 4.1 (an older draft of this plan said 4.1). GStreamer plugins are needed for audio
  (`docs/troubleshooting-linux.md`).

## 8. Distribution while the repository is private

Release assets of a private repository need a GitHub account with access. Options, simplest first:
(a) invite the testers as read-only collaborators; (b) upload the release files to the project's S3 bucket and
send links; (c) a public repository that holds only releases. Decide before the first tag. The
`releases/latest/download/...` alias works only on public repositories.

## 9. Install guide (`docs/install.md`, one page)

Written last, against the real file names, and tested by following it on real machines. One short section per
OS: download, verify the checksum (optional), install, first launch, and what to do when the OS blocks it.

- **macOS:** first open is blocked. Click "Done", then System Settings → Privacy & Security → "Open Anyway"
  (macOS 15 removed the right-click shortcut). Fallback: `xattr -dr com.apple.quarantine /Applications/mxklab.app`.
  Apple Silicon testers with a problem can use the Intel build under Rosetta.
- **Windows 11:** SmartScreen shows "Windows protected your PC": More info → Run anyway. The two executables
  are unsigned, so Defender may also ask.
- **Linux (Ubuntu 26.04):** `sudo apt install ./mxklab_<version>_amd64.deb`, then start it from the menu or `mxklab`.

Marked in the file as written from documentation until each step has been done on a real machine.

## 10. Signing (before the preview release)

- **macOS:** Apple Developer Program ($99/yr), Developer ID certificate, hardened runtime, `notarytool`, staple.
  Needs secrets (`APPLE_CERT_P12`, password, team and notary credentials) and the same signing for the
  bundled `xkl-ws` and dylibs. Once notarized, the install guide's macOS section shrinks to "open it".
  The Mac App Store is a different question: its sandbox may not allow spawning the sidecar. Test before paying
  for store placement.
- **Windows:** unsigned SmartScreen warnings fade only with reputation or a code-signing certificate; revisit with
  the preview.
- **Homebrew casks do not avoid Gatekeeper** (the first draft said they did), and Homebrew is moving away from
  unsigned casks *(unverified)*: not an alpha channel.
- The Microsoft Store (MSIX) is out of scope for now.

## 11. Cost

While the repository is private, macOS minutes bill at about ten times the Linux rate, and there are two macOS
legs plus the xkl-ws builds. Running the full matrix only on tags and dispatches keeps that to a few releases a
month; check the plan's included minutes before the first run. Cache the Go and bun directories and vcpkg's
binary cache.

## 12. Order of work (one branch and PR per step)

1. **Shell compiles on Windows and macOS:** sidecar split by build tag, `os.UserHomeDir`, xkl-ws found next to the
   executable, `--version`, headless self-check, log file for the windowed Windows build.
2. **xkl-ws portability spike** (macOS, then Windows; Arrow question; legacy C on MSVC).
3. **xkl-ws release workflow** (per-OS binaries as release assets).
4. **Workshop workflow:** the Linux gate on PRs; the matrix on tags and dispatch; packages.
5. **`docs/install.md`**, then a walk-through on the Windows 11 machine, WSL Ubuntu (Linux), and the two Intel
   Macs. The arm64 Mac build has only the CI self-check until a tester with an M Mac tries it.
6. **Tag `v0.1.0-alpha.1`** as a prerelease and invite testers.
7. Later: Apple Developer enrolment, signing and notarization, then the preview release.

## 13. Not verified

Runner labels (`macos-15-intel`, `ubuntu:26.04` image availability), the Intel runner end date, whether the
legacy C compiles on Windows, Arrow's necessity, Windows cgo/`-race` in the
test suite, the Gatekeeper and SmartScreen click paths, and all prices and quotas.
