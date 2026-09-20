# annotation-schema

The document types of mxklab, defined once in Zod, and the JSON Schema generated from them. Step **A2** of `docs/design/00-plan.md`; designs 04 and 07; decisions **W38** and **W41**.

The gateway (Go) validates what a client stores against the JSON Schema in `schemas/`; the client validates with the Zod in `src/`. The two have to agree, and a test makes sure they do.

```sh
bun install
bun run test       # vitest: fixtures against Zod and the generated JSON Schema
bun run lint
bun run check      # tsc --noEmit
bun run generate   # rewrite schemas/ from src/
```

`schemas/` is **committed** because the Go gateway embeds it and is built without Node. `test/generated.test.ts` fails if it differs from what `generate` would write.

## Document types

A document names its type in its top-level `schema` field. The gateway rejects an object with none, or an unknown one (design 04).

| `schema` | File | Holds |
|---|---|---|
| `xkl.annotation/1` | `<name>.annot.json` | tiers of interval and point items for one recording |
| `xkl.annotation-schema/1` | `annotation-schema.json` | a corpus's alphabets, tier templates and rules |
| `xkl.recording-meta/1` | `<name>.meta.json` | speaker, licence, consent, retention |

Settings and workspaces get their types in the steps that build them.

## What a schema may say

Only what **both** Zod and JSON Schema can say. No `.refine()`, no transforms, no `z.custom()`: the Go side validates the generated JSON Schema, and a refine is silently dropped from it, which would make the client stricter than the server without anything failing. Rules that relate two fields (an interval starts before it ends, a child lies inside its parent) belong to the rules engine in `annotation-core`. Two fixtures state this: `annotation.end-before-start.json` and `annotation.point-outside-parent.json` are valid *as structure*.

String lengths mean the same on both sides because **Zod 4 counts code points**, as JSON Schema does (it calls `util.codePointLength` for `min`, `max` and `length`), not UTF-16 code units like `.length`. Two fixtures with 200 and 201 emoji and `test/unicode.test.ts` pin this, so a Zod release that changed it fails with the reason in its name. A bound written with `.refine()` and `.length` would silently differ, which is the same trap as any other refine.

Also enforced by tests: every object is closed (a misspelt key is an error), there is no map with data-dependent keys (the finder searches by path, design 06), and no `$ref` leaves the file.

## Choices made here, for review

Cheap to change now, expensive once documents exist.

- **`_provenance`** is the reserved server-set block; the gateway strips and rewrites it. The underscore marks it as the server's.
- **`$id`** is `https://schemas.officinavoce.it/<schema id>`.
- **Attributes are a list of `{key, value}` pairs**, not a map, so keys stay fixed identifiers.
- **`symbol_encoding`** (`ipa` or `xsampa`) is stated once per corpus in the annotation schema, which is how "never both" (Q39) becomes structure.
- **Alphabets** carry `closed` and `case_sensitive`. An open alphabet reports unknown labels instead of refusing them, because the LaMIT modification tiers hold free notes.
- **Rules**: `containment` and `alphabet` are built in; any other type must be named `x-...` (the extension point, Q64). **Tiling is not a rule**: an interval tier always tiles.
- **Tier `role`** (`manual`, `predicted`, `modification`) and `modifies_tier_id` carry the LaMIT prediction/modification pairing.
- **Annotation `variant`** (`label`, `primary`) carries Q79. That exactly one variant is primary is a corpus rule.
- Times are integer samples at the recording's rate (W7); `UtcTime` accepts only `...Z`.

## Fixtures

`fixtures/manifest.json` lists every document, whether it is valid, why, and for an invalid one the JSON Pointer where it goes wrong. Both validators must flag **exactly that pointer**. Before comparing, errors are normalised: the generic "no branch matched" error of a union is dropped; of a union's branches only the closest (fewest problems) is kept, because the others complain about fields that are fine; a missing or unknown key is located at the key; and every pointer token is escaped per RFC 6901 (`~` as `~0`, `/` as `~1`), so a stray key named `recording/name` is not mistaken for the valid field `recording` → `name`. `test/locations.test.ts` shows that a root error, a union error, a sibling field of the wrong branch, or an unescaped token cannot satisfy the check. They are plain JSON so the Go gateway can run the same ones through its validator, which is the second half of the equivalence gate.

## Tooling note

TypeScript is pinned to 6 like `ui/`: `typescript-eslint` does not yet support 7. `ajv` is a dev dependency used only to run the generated JSON Schema in tests, configured like the Go validator (2020-12, strict, `format` as annotation).
