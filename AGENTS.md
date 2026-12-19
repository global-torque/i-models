# Repository guide

## Ownership

This repository owns shared Go persistence models, enums, schema projections, and established persistence helpers. Canonical migration history belongs to `migration-service`; application services own decisions about whether business operations are allowed.

## Source map and contracts

`models/models.go` anchors the model package; domain packages such as `investments/`, `offers/`, `wallets/`, and `filers/` contain persistence types and helpers. Keep database names, nullability, enum values, and query semantics compatible with the migration schema and consumers. Model types describe stored data and do not confer workflow ownership.

Before planning, implementing, testing, or reviewing Go changes, every agent must load and apply the `golang-pro` skill in its own session. For shared `go-common` helper work, read the applicable module documentation and verify APIs against the versions pinned in this repository's `go.mod`. For model or persistence changes, also load and apply the `i-models` skill in your own session.

For technical decisions or edits, every role, including architecture and technical reviewers, must follow the shared Framework documentation and skill evidence rule in its own session. For `github.com/global-torque/go-common/...` packages, read the `golang-pro` skill reference `references/go-common-v2.md`, the README shipped with the relevant component module when it matches the pinned major, and the exact package source selected by this repository's `go.mod`. Component majors are independent. If the component module README describes another major, use the README shipped with the pinned module, if present. Verify model API claims against the actual `i-models` source revision being changed or consumed.

## Verification

The assigned check role is `golang-check`. `./make.sh test` runs Go tests. The `lint` target uses golangci-lint with `--fix` and mutates files; do not use it as a check. Run only with dependencies and any required non-production database already available.

## Agent responsibilities

Resolve agents and skills by ID through OpenCode discovery. Read references relative to the loaded skill's base directory.

| Step or responsibility | Agent source |
| --- | --- |
| Primary-owned steps and decisions | `primary`: [AGENTS.md](./AGENTS.md) |
| Research report required before complexity assessment | `scout` |
| Approved review remediation | `fixer` |
| Specialist review (optional) | `review` |
| Independent report synthesis | `review-consensus` |
| Repository verifications | `golang-check` |
| Execute required checks | `golang-check` |
| Review-fix verification only | `verify` |
| Test-value review | `test-value-review` |
