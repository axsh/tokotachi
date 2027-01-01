# Release Notes

## What's New

- `tt prompt compile`, `tt prompt deploy`, and `tt prompt update` load manifests from `prompts/manifest/extensions/{app-name}/`. You do not need to add extension globs to `project.yaml`.
- Extension files keep kebab-case `id` values that match the file name. After schema validation, the compiler rewrites each id to `{id}.{app-name}`.
- Extension capabilities and procedures are deployed as `{id}.{app-name}`. Cursor, Codex, and Claude Code write `{skills}/{id}.{app-name}/SKILL.md`. Antigravity writes procedures to `{workflows}/{id}.{app-name}.md`. Policies are written as `{id}.{app-name}` with the target rule extension.
- Same-app `uses_capabilities` and body references such as `{{capability:example}}` are rewritten to the namespaced id. References to `code_content` ids stay unchanged.
- Files directly under `prompts/manifest/extensions/`, including `README.md`, are skipped. Only directories are treated as extension apps. The catalog original now includes `prompts/manifest/extensions/README.md`.
- Digest calculation includes loaded extension manifests. Adding a skipped README does not change the digest.

## Fixes

- An `extensions` directory that contains only documentation files no longer fails compile, deploy, update, or digest calculation.

## Compatibility

- Repositories without `prompts/manifest/extensions/` behave as before.
- Extra files under an app directory, such as `extensions/billing/notes.md`, still fail compile.
- Invalid `app-name` values, Windows reserved names, and symbolic links or junctions remain compile errors.
- Older `tt` versions ignore the `extensions` directory. After this release, keep extra files out of each `{app-name}` directory.

## Upgrade

1. Install v0.12.0 (the Windows installer, Homebrew, or the archives in this release).
2. Place external manifests under `prompts/manifest/extensions/{app-name}/` when you need them. A README directly under `extensions/` is allowed.
