# Terraform provider for Testudo

Manage the configuration model of a [Testudo](https://github.com/noahzmr/testudo) firewall (zones, aliases, filter rules, and later every model kind) with Terraform or OpenTofu.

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

> Status: in development. No resources are available yet; see [#1](https://github.com/dateo/terraform-provider-testudo/issues/1) for the plan towards v0.1.0.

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

### The API schema

`api/openapi.json` is a copy of Testudo's `internal/model/schema/openapi.json`; `api/SOURCE` records the Testudo commit it came from. Update it with

```sh
scripts/sync-schema.sh v1.2.3                                 # clones noahzmr/testudo
TESTUDO_SRC=../../noahzmr/testudo scripts/sync-schema.sh main # uses a local clone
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

Pushing a `v*` tag runs `.github/workflows/release.yml`, which builds, signs and publishes the release with goreleaser. It needs the repository secrets `GPG_PRIVATE_KEY` and `PASSPHRASE`.

## License

[MPL-2.0](LICENSE)
