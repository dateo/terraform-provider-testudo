# Security policy

## Reporting a vulnerability

Please report security problems **privately** through GitHub's security
advisories, not in a public issue, pull request or discussion:

**<https://github.com/dateo/terraform-provider-testudo/security/advisories/new>**
(the repository's *Security* tab → *Report a vulnerability*)

If you cannot use GitHub, e-mail **<info+security@dateo.io>** instead.

Only the maintainers see the report. Please include:

- the provider version (`terraform version` lists it, or the
  `.terraform.lock.hcl` entry for `dateo/testudo`), the Terraform or OpenTofu
  version, and the Testudo version it talks to;
- what an attacker can do, and what they need for it (access to the
  Terraform configuration, the state, the plan output, the network between
  Terraform and Testudo, the Testudo API);
- the steps or a proof of concept, and anything you know about a fix.

## Security contacts

| Who | Role | Contact |
|---|---|---|
| dateo security | security contact | <info+security@dateo.io>, or a GitHub security advisory (above) |

## What happens next

The maintainer aims to acknowledge a report within 7 days, agrees on a
disclosure date with you, fixes the problem in a patch release and
publishes the advisory with it (GitHub can assign a CVE). You are credited
in the advisory unless you prefer not to be.

## Supported versions

| Version | Security fixes |
|---|---|
| the latest 0.x release | yes |
| older releases | no, update to the latest release |

## Scope

The provider changes a firewall's configuration with an API token, so
these matter most:

- secrets reaching Terraform state, plan output or logs: the API token,
  write-only arguments (`*_wo`: credential values, passwords, private
  keys, client secrets) and the names of Testudo's secret-store entries
  must never be stored or printed;
- the connection to Testudo: TLS verification with `ca_cert_pem`, and
  anything that turns it off without `insecure = true`;
- changes the provider applies that the plan did not show, or that bypass
  Testudo's commit-confirm;
- the release archives, `SHA256SUMS` and its GPG signature.

Problems in Testudo itself belong to
[dateo/testudo](https://github.com/dateo/testudo/security); problems in
Terraform, OpenTofu or the HashiCorp plugin libraries belong to their
projects. Tell us too if the provider uses them unsafely.
