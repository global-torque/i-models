# Repository guide

## Ownership

This repository owns shared Go persistence models, enums, schema projections, and established persistence helpers. Canonical migration history belongs to `migration-service`; application services own decisions about whether business operations are allowed.

## Source map and contracts

`models/models.go` anchors the model package; domain packages such as `investments/`, `offers/`, `wallets/`, and `filers/` contain persistence types and helpers. Keep database names, nullability, enum values, and query semantics compatible with the migration schema and consumers. Model types describe stored data and do not confer workflow ownership.

Before planning, implementing, testing, or reviewing Go changes, every agent must load and apply the `golang-pro` skill in its own session. For shared `go-common` helper work, read the applicable module documentation and verify APIs against the versions pinned in this repository's `go.mod`. For model or persistence changes, also load and apply the `i-models` skill in your own session.

For technical decisions or edits, every role, including architecture and technical reviewers, must follow the shared [framework documentation and skill evidence rule](../AGENTS.md#framework-documentation-and-skill-evidence) in its own session. For `github.com/global-torque/go-common/...` packages, read `../.agents/skills/golang-pro/references/go-common-v2.md`, the relevant `../go-common/<component>/readme.md` when it matches the pinned major, and the exact package source selected by this repository's `go.mod`. Component majors are independent. If the local README describes another major, use the README shipped with the pinned module, if present. Verify model API claims against the actual `i-models` source revision being changed or consumed.

## Verification

The assigned check role is `golang-check`. `./make.sh test` runs Go tests. The `lint` target uses golangci-lint with `--fix` and mutates files; do not use it as a check. Run only with dependencies and any required non-production database already available.
