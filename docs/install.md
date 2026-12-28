# Installing mxklab

**Early release for evaluation and feedback only.** All features are subject to change.

mxklab needs nothing else installed. It starts its analysis service, `xkl-ws`, by itself and stops it when
you close the window. The app is not signed yet, so your system warns you the first time you open it.

## Which file

| Your computer | File |
|---|---|
| Windows 11 | `mxklab-<version>-windows-x64.zip` |
| Mac with an Apple chip (M1 or later), macOS 15 or later | `mxklab-<version>-macos-arm64.zip` |
| Mac with an Intel chip, macOS 15 or later | `mxklab-<version>-macos-x64.zip` |

To see which chip a Mac has: Apple menu, About This Mac.

## Windows

1. Right-click the zip file and choose **Extract All**.
2. Open the `mxklab` folder and double-click `mxklab.exe`. Keep the `xkl-ws` folder next to it.
3. If Windows shows "Windows protected your PC", click **More info**, then **Run anyway**.

## macOS

1. Double-click the zip file. In the `mxklab` folder, drag `mxklab.app` to Applications.
2. Open it. macOS refuses the first time: click **Done**.
3. Open System Settings, Privacy & Security, scroll down and click **Open Anyway** next to mxklab.

If macOS still refuses, run this in Terminal, then open the app again:

    xattr -dr com.apple.quarantine /Applications/mxklab.app

## Your files

Recordings and annotations are kept on your computer, in your user folder. Nothing is uploaded.

## Annotations

mxklab reads annotations kept in the same folder as the recording, with the same name before the extension:

| Corpus | Files beside `name.wav` |
|---|---|
| Praat (LaMIT) | `name.TextGrid`, or `name_something.TextGrid` |
| TIMIT | `name.phn` and `name.wrd` (and `name.txt`) |
| Buckeye | `name.words` and `name.phones` (and `name.log`) |

They are imported when you first open the recording, into a `.annot.json` file beside it. The originals are not
changed. For LaMIT, open each speaker's `Audio_and_labels` folder.

## Feedback

Please report problems and suggestions at https://github.com/speech-coder/xkl-workshop/issues, with the
version (the name of the file you downloaded) and your system.
