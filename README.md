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

provider "testudo" {}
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

`make docs` needs a `terraform` binary on the `PATH`.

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
