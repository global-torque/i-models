# Repository guide

## Ownership

This repository owns shared Go persistence models, enums, schema projections, and established persistence helpers. Canonical migration history belongs to `migration-service`; application services own decisions about whether business operations are allowed.

## Source map and contracts

`models/models.go` anchors the model package; domain packages such as `investments/`, `offers/`, `wallets/`, and `filers/` contain persistence types and helpers. Keep database names, nullability, enum values, and query semantics compatible with the migration schema and consumers. Model types describe stored data and do not confer workflow ownership.

Before planning, implementing, testing, or reviewing Go changes, every agent must load and apply the `golang-pro` skill in its own session. For shared `go-common` helper work, read the applicable module documentation and verify APIs against the versions pinned in this repository's `go.mod`. For model or persistence changes, also load and apply the `i-models` skill.

## Verification

The assigned check role is `golang-check`. `./make.sh test` runs Go tests. The `lint` target uses golangci-lint with `--fix` and mutates files; do not use it as a check. Run only with dependencies and any required non-production database already available.
