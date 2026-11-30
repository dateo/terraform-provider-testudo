# Changelog

All notable changes to this provider are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/).

## Unreleased

### Added

- Repository scaffold: an empty `testudo` provider on the Terraform Plugin Framework (protocol 6), CI, documentation generation and release configuration.
- Provider configuration: `endpoint`, `token`, `ca_cert_pem`, `insecure` and `timeout`, with the environment variables `TESTUDO_ENDPOINT`, `TESTUDO_TOKEN` and `TESTUDO_INSECURE`. The provider checks the token against `/api/v1/whoami` when it starts.
- API client for Testudo's configuration API, with retries on `503 not_leader`/`no_quorum` and on connection errors.
- `scripts/sync-schema.sh <ref>` vendors Testudo's OpenAPI document into `api/openapi.json`.
