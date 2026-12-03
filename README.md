# Terraform provider for Testudo

Terraform and OpenTofu provider for the configuration model of a [Testudo](https://github.com/dateo/testudo) firewall. It manages zones, aliases, filter rules and nearly every other kind of Testudo's model.

```hcl
terraform {
  required_providers {
    testudo = {
      source = "dateo/testudo"
    }
  }
}

provider "testudo" {
  endpoint = "https://fw.example.net:8443" # or TESTUDO_ENDPOINT
  token    = var.testudo_token             # or TESTUDO_TOKEN
}
```

> Status: v0.2.0 is the latest release ([CHANGELOG](CHANGELOG.md)); the provider is not yet published in the Terraform or OpenTofu registry. It covers every kind of Testudo's model but the few the changelog lists: a resource per kind (cluster membership and failover kinds only as data sources), each with a data source by id or name and a list data source ([docs](docs/)). Every change is applied and confirmed one at a time; see the [commit-confirm guide](docs/guides/commit-confirm.md).

## Codebases

- This repository: the provider, its generator (`internal/gen`, driven by `kinds.yaml`), the documentation in `docs/` and the examples.
- [dateo/testudo](https://github.com/dateo/testudo): the firewall whose API the provider drives. `api/openapi.json` is a copy of its schema (see [The API schema](#the-api-schema)).

## Requirements

- [Terraform](https://developer.hashicorp.com/terraform/downloads) 1.0 or later, or [OpenTofu](https://opentofu.org/)
- [Go](https://go.dev/doc/install) (the version in `go.mod`) to build the provider

## Development

| Command         | What it does                                                   |
|-----------------|----------------------------------------------------------------|
| `make build`    | Build `terraform-provider-testudo` in the repository root      |
| `make install`  | Install the binary into `$(go env GOPATH)/bin`                 |
| `make test`     | Run the unit tests                                             |
| `make testacc`  | Run the acceptance tests against a live Testudo (`TF_ACC=1`)   |
| `make lint`     | Run golangci-lint                                              |
| `make generate` | Run `go generate ./...`                                        |
| `make docs`     | Regenerate `docs/` with tfplugindocs                           |
| `make ci`       | Everything `test.yml` checks: build, lint, unit tests, and no diff after generate |

`make docs` needs a `terraform` binary on the `PATH`.

### Acceptance tests

`scripts/testenv.sh` runs a Testudo for the acceptance tests in a container with its own network namespace. It builds Testudo at the commit in `api/SOURCE` and creates an API token over Testudo's control socket. It needs Docker (or Podman with `DOCKER=podman`) and Go.

```sh
TESTUDO_SRC=../../dateo/testudo scripts/testenv.sh up   # or TESTUDO_REPO=git@github.com:dateo/testudo.git
eval "$(scripts/testenv.sh env)"                           # TESTUDO_ENDPOINT, TESTUDO_TOKEN, TESTUDO_INSECURE=1
make testacc
scripts/testenv.sh down
```

`up` always starts from an empty model. While the target is running, `up` refuses, so it cannot cut off a test run that is using it; `scripts/testenv.sh up --force` replaces it, which is the reset between runs. In GitHub Actions, the `testacc` job reads `dateo/testudo` with the `TESTUDO_REPO_TOKEN` secret, a token with read access to that repository.

### The API schema

`api/openapi.json` is a copy of Testudo's `internal/model/schema/openapi.json`; `api/SOURCE` records the Testudo commit it came from. Update it with

```sh
scripts/sync-schema.sh v1.2.3                                 # clones dateo/testudo
TESTUDO_SRC=../../dateo/testudo scripts/sync-schema.sh main # uses a local clone
```

### Using a local build

Install the provider with `make install`, then point Terraform at it in `~/.terraformrc`:

```hcl
provider_installation {
  dev_overrides {
    "dateo/testudo" = "/home/<you>/go/bin"
  }
  direct {}
}
```

With `dev_overrides`, skip `terraform init` and run `terraform plan` directly.

## Releasing

Releases are signed with the dateo release key (RSA-4096, fingerprint `8BF7BE3AB8235413EFD39E3D0DDB67C1D404D116`) and built by goreleaser from `.goreleaser.yml`, in the layout the Terraform and OpenTofu registries expect.

GitHub Actions runs the `test` workflow, but the repository does not have the release secrets `GPG_PRIVATE_KEY` and `PASSPHRASE`, so `.github/workflows/release.yml` fails at the GPG import step on every `v*` tag. Release from a machine that holds the key:

```sh
scripts/release-local.sh --snapshot     # dry run: builds every archive, signs and publishes nothing
git checkout main && git pull
git tag -a vX.Y.Z -m "vX.Y.Z" && git push origin vX.Y.Z
scripts/release-local.sh vX.Y.Z         # asks for the key's passphrase once, then builds, signs and publishes
```

It needs `gpg` with the key, and `GITHUB_TOKEN` (or a logged-in `gh`). goreleaser is downloaded into `.tools/`, pinned and checksum-checked.

Once those secrets are set, pushing a `v*` tag publishes the release through `.github/workflows/release.yml` instead.

## Contributing and security

See [CONTRIBUTING.md](CONTRIBUTING.md) for bug reports and pull requests. Report security problems privately, as described in [SECURITY.md](SECURITY.md).

## License

[Apache-2.0](LICENSE). See [NOTICE](NOTICE) for copyright and attributions.
