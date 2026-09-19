# Design 10 — Settings and preferences

*Rewritten for JSON objects in the user root (02, 04). Answers incorporated: override rules (Q27), analysis schema derived live (Q26), no automatic persistence from panel controls (Q28), searchable fields (Q29), theme boot cache (Q30).*

## Scopes

```
 built-in defaults  ◄──  user  ◄──  workspace override
 (Motif values, W25,     settings/user.json     inside workspaces/<id>.json
  shipped in code)
```

A value comes from the most specific scope that sets it. A workspace override stores **only the keys it changes**; everything else is inherited, so a global change reaches every workspace that has not overridden it. An override can be cleared back to "inherit"; "reset to default" returns to the original Motif-derived value. **Copying** settings between workspaces copies override objects, never resolved values.

## Stored objects

| Object | Schema | Notes |
|---|---|---|
| `settings/user.json` | `xkl.settings/1` | **Preferences** (theme dark/light/sand, default workspace layout, interface choices, last route per device) and **analysis settings** |
| Override in each workspace | part of `xkl.workspace/1` | Keys changed for that workspace only |

Both go through the gateway (04): schema checked, versioned, and indexed so parameter names and workspace names are searchable (Q29). No database, so none of the earlier JSON-column or sentinel-key concerns apply.

## Analysis settings come from the service, not from us (Q26)

Spectrum window (25.6 ms default), DFT size, LPC order (2–20, default 14 from the original, W32), spectrogram window (6.4 ms wideband or 25.6 ms narrowband), contrast range, and which curves are shown are exactly what `xkl-ws` accepts. W22 says the schema of an analyzer is discovered from `/capabilities`, because a copy drifts silently. So:

- the settings page builds the analysis section from the live capabilities;
- values are validated against that schema in the client, and an invalid stored value is **flagged and replaced by the default for display, never silently clamped** (W32);
- the stored document keeps unknown keys until the user clears them, so an analyzer that is temporarily unavailable does not erase settings.

The gateway can only check the structural schema of the settings object (key names, types of the preference part, a free object for analysis). The detailed analysis check is the client's, against the service's own schema. The first release can hand-build the common parameters and generate the rest.

## Theme and the first paint (Q30)

The theme is applied by an inline script before the application loads, from `localStorage` under the unchanged key `xkl.theme` (Q2), so there is no flash of the wrong colours. That cache serves the login screen, where no preferences exist yet. After login the stored value is authoritative and refreshes the cache; a new device follows `prefers-color-scheme` until then (W28).

## In-panel controls (Q28)

Changing LPC order or the curve checkboxes inside a panel changes the view only. An explicit **"make this the workspace default"** writes it into the workspace override. Nothing persists implicitly.

## Pages

`/settings` has **Me** and **This workspace** sections, per-item "inherited from" badges, reset buttons, and "copy from workspace…". First login lands here with sensible defaults already filled in, so it is a confirmation, not an empty form. On desktop, the same page works with no login, with the local-only banner visible.

## Search (Q29)

Parameter names, workspace names and recording names are found by the generic JSON flattening in phase 1 of the finder (06); no special format is needed.

## Testing

Pure tests for resolution order, partial override, clearing, and copy; schema-drift test with a stub capabilities that removes a parameter; gateway contract tests; a known-bad resolver (returns the workspace value when the key is absent) must fail a test.

## Risks

Schema-driven forms are harder to make attractive and accessible than hand-built ones.

## Open points

None new beyond Q46 and Q49 (history retention for settings).
