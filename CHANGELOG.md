# Changelog

All notable changes to this provider are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/).

## Unreleased

### Added

- Repository scaffold: an empty `testudo` provider on the Terraform Plugin Framework (protocol 6), CI, documentation generation and release configuration.
- Provider configuration: `endpoint`, `token`, `ca_cert_pem`, `insecure` and `timeout`, with the environment variables `TESTUDO_ENDPOINT`, `TESTUDO_TOKEN` and `TESTUDO_INSECURE`. The provider checks the token against `/api/v1/whoami` when it starts.
- API client for Testudo's configuration API, with retries on `503 not_leader`/`no_quorum` and on connection errors.
- Write path with commit-confirm: writes are serialized inside the provider and confirmed straight away. The provider confirms only its own pending change (by index), waits with backoff (1 s up to 15 s) while another actor's change is pending, and reports failed stages, failed confirms, conflicts (with the changed fields) and objects still in use as diagnostics.
- Generator (`internal/gen`, run by `go generate ./...`): resources and data sources for the kinds in `kinds.yaml`, generated from `api/openapi.json`.
- Resources `testudo_zone`, `testudo_alias`, `testudo_filter_rule` with import by id, and data sources `testudo_zone(s)`, `testudo_alias(es)`, `testudo_filter_rule(s)`.
- `testudo_filter_rule`: `from_addresses`, `to_addresses` and `services` are lists of `{ ref, literal, negate }`, the form Testudo stores them in (its schema still describes them as id lists, noahzmr/testudo#39).
- Acceptance tests for the three resources against a real Testudo: lifecycle and import, references, drift, deleting an object still in use, 20 rules in parallel, and 422 field messages.
- Examples for every resource and data source, and the guide *Commit-confirm: how changes reach the firewall*.
- `scripts/testenv.sh up|down|env|logs`: a Testudo at the `api/SOURCE` commit in a container for acceptance tests, and a `testacc` CI job that uses it.
- `scripts/sync-schema.sh <ref>` vendors Testudo's OpenAPI document into `api/openapi.json`.
