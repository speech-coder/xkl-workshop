# Fonts bundled with the app

All three families are licensed under the SIL Open Font License 1.1 (texts in `licenses/`). Bundling
them in this MIT-licensed application is what the licence permits; the conditions are that these
licence texts stay with the fonts, and that the fonts are not sold on their own. The files here are
the **unmodified** upstream web builds (not subset, not re-compressed), because two of the families
declare Reserved Font Names, which a modified copy may not keep. `fonts.test.ts` checks the files
against the checksums below, so a replaced or re-subset file fails a test instead of shipping.

| Family | Used for | Files | Upstream, version |
|---|---|---|---|
| IBM Plex Sans | the interface (400, 500, 600) | `IBMPlexSans-Regular/Medium/SemiBold.woff2` | `@ibm/plex-sans` 1.1.0 (npm), `fonts/complete/woff2` |
| Charis SIL | annotations, and the fallback for any IPA symbol the other fonts lack | `Charis-Regular.woff2` | silnrsi/font-charis v7.000, `web/` |
| Lilex | code: key names | `Lilex-Regular.woff2` | mishamyrt/Lilex 2.630, `webfonts/` |

Why Charis SIL for annotations: IBM Plex Sans and Lilex contain 1 of the 96 IPA Extensions
characters and few of the diacritics, so IPA symbols in them fall back to whatever the system has
(or an empty box). Charis SIL has the whole IPA Extensions block, the modifier letters and the
phonetic extensions, and keeps `a` and `ɑ` visibly different. Andika (SIL's sans-serif) was
measured too and rejected: its `a` and `ɑ` are the same single-storey shape.

SHA-256 of the files:

```
3c8db45ec0290a8b05250d221c2d42d85f34bcc5a149fcc646ca907edfc1048f  Charis-Regular.woff2
5660f8a658f8bb50dbc005232f885eadffd2bc1c235c4f6fbb63469d1f9cde6d  IBMPlexSans-Medium.woff2
ba711a3085ff9f27440b6b9c4550cfc47c97bf36591d5da958b975bb3add8c1a  IBMPlexSans-Regular.woff2
f78048030eab62e860efa39a0df79e2e5581bf122eb95b9bc42c0b8a4988d205  IBMPlexSans-SemiBold.woff2
088975248bb5eae7ec9d8ed5004e765e1b98ae0e69f700903e6b422359494135  Lilex-Regular.woff2
```
