# Contributing to the Terraform provider for Testudo

Thank you for helping. Bug reports, fixes, acceptance tests, examples and
documentation are all welcome.

## Reporting a bug

Open an issue with the **Bug report** template
(<https://github.com/dateo/terraform-provider-testudo/issues/new?template=bug_report.yml>).
It asks for what makes a report useful:

- the provider version, the Terraform or OpenTofu version
  (`terraform version`) and the Testudo version;
- the resource or data source and a minimal configuration that shows the
  problem;
- what happened and what you expected: the error, or the plan or apply
  output;
- for API problems, the log with `TF_LOG=DEBUG` (remove tokens, addresses
  and names you do not want public).

Security problems are not reported in public issues: see
[SECURITY.md](SECURITY.md). They go to a private GitHub security advisory.

## Proposing a change

1. For anything larger than a fix, open an issue first and describe the
   problem and the approach; that saves work on both sides.
2. Fork the repository and work on a branch. `main` only changes through
   pull requests.
3. Build and test as described in the README's
   [Development](README.md#development) section: `make ci` runs what CI
   runs (build, lint, unit tests, no diff after `make generate`). Changes
   to resources need acceptance tests (`make testacc` against the
   Testudo from `scripts/testenv.sh`).
4. Resources are generated from `kinds.yaml` and `api/openapi.json`: change
   the generator or `kinds.yaml`, run `make generate` and commit the
   generated code and `docs/` with it. Do not edit `zz_generated_*.go` or
   `docs/` by hand; the documentation comes from `templates/` and
   `examples/`.
5. Add a line to [CHANGELOG.md](CHANGELOG.md), under an **Unreleased**
   heading above the latest release, when users will notice the change.
6. Open a pull request against `main`. CI must pass; the maintainer reviews
   every pull request before it is merged.

## Rules for changes

- **Commit messages**: a short subject in the conventional form
  (`feat:`, `fix:`, `docs:`, `chore:` …), then why and how in plain
  sentences.
- **No secrets in state**: secret values are write-only arguments or live
  in Testudo credentials; they never become computed attributes.
- **No new dependencies** without discussing them in an issue first.
- **No binaries or secrets** in the repository: release artifacts come from
  goreleaser, tokens from the environment.
- **License**: the provider is licensed under the Mozilla Public License
  2.0 ([LICENSE](LICENSE)). By contributing you agree that your
  contribution is licensed under it. New Go files start with the header

  ```go
  // Copyright (c) dateo
  // SPDX-License-Identifier: MPL-2.0
  ```
