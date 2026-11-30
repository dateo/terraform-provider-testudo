---
page_title: "Commit-confirm: how changes reach the firewall"
subcategory: ""
description: |-
  How the provider applies and confirms every change, the 60 second safety net, and what happens when a rule cuts the provider off.
---

# Commit-confirm: how changes reach the firewall

Testudo never keeps a change that nobody confirmed. Every change is applied to the running firewall right away. It then has to be confirmed within 60 seconds, or Testudo rolls it back by itself. This protects you from a rule that locks you out: if nobody can reach Testudo any more to confirm, the change undoes itself.

The provider works with this mechanism. You do not need to confirm anything by hand.

## What happens on `terraform apply`

Terraform has no "end of apply" step that a provider could hook into, so the provider does not collect all changes into one transaction. **Each create, update and delete is its own commit-confirm cycle:**

1. The provider sends the change (`POST`, `PUT` or `DELETE`). Testudo checks it, renders the configuration of every daemon it touches, and applies it.
2. Testudo answers in one of two ways:
   - **Applied directly:** the change altered nothing running, such as a label. There is nothing to confirm, and the write is done.
   - **Pending:** the change is live and waits for confirmation. The answer names its index and the deadline, 60 seconds from now.
3. For a pending change, the provider asks Testudo which change is pending. It confirms only when that is **its own** change, by index. It never confirms a change someone else made.

An apply that creates 20 rules therefore runs 20 cycles, one after another. If the 15th fails, the first 14 stay applied and confirmed, and Terraform's state records them. Fix the problem and apply again; Terraform continues where it stopped.

## One change at a time

Testudo holds at most one change pending at a time. While one waits, every other write is refused with `423 Locked`.

- **Your own apply:** the provider sends its writes one at a time, even though Terraform runs up to 10 operations in parallel by default. It never runs into its own pending change, so `-parallelism` changes nothing for Testudo resources.
- **Someone else's change** (in the console, another Terraform run, Ansible): the provider waits for it to be confirmed or rolled back. It tries again after 1, 2, 4 and 8 seconds, then every 15 seconds. The wait is bounded by the resource's `timeouts` (default 10 minutes):

  ```terraform
  resource "testudo_filter_rule" "example" {
    # ...
    timeouts = {
      create = "20m"
      update = "20m"
      delete = "20m"
    }
  }
  ```

  If the time runs out, the error names the pending change, who made it and its deadline.

## When something fails

| What happens | What you see | What is left |
|---|---|---|
| Testudo refuses the change (validation, a missing reference, an object still in use) | The error from Testudo, at the attribute it concerns | Nothing changed |
| A stage fails while applying, e.g. `nft` rejects the ruleset (`502`) | The stage, the phase, and whether Testudo rolled back | Testudo rolled back; nothing is pending |
| The object changed outside Terraform since the last refresh (`409`) | The changed fields, and a hint to run `terraform apply -refresh-only` | Nothing changed |
| The change was applied, but the provider could not confirm it | That the change was not confirmed, and when Testudo rolls it back | See below |

## When a rule cuts the provider off

Testudo keeps SSH and the port of its own console and API open in the ruleset it renders. A change can still cut the path between Terraform and Testudo, though:
- a rule or zone change on the interface Terraform's traffic comes in on
- a route or NAT change
- a firewall in between

When that happens:

1. The change is applied, and the connection drops, either before the answer arrives or before the provider can confirm.
2. The provider tries to roll the change back itself, once, and only if its own change is still the pending one. It cannot reach Testudo, so this fails too.
3. **After 60 seconds without a confirmation, Testudo rolls the change back by itself.** Access comes back. The same happens if Testudo restarts while a change is pending: on start it rolls back what was never confirmed.
4. Terraform reports an error that gives the rollback deadline:
   - For a **create**, the new object stays in state as *tainted*, so the next apply replaces it instead of creating a duplicate.
   - For an **update**, the state keeps the old values, so the next plan shows the change again.

Before you apply again, change the configuration so it no longer cuts your own path. Otherwise the same thing happens on every apply: the change goes live, cuts the provider off, and rolls back 60 seconds later.

~> **Changes that are already confirmed are not rolled back.** The safety net covers only the one change that is pending. In an apply with several changes, an earlier change can prepare the lockout and a later one complete it. The earlier one stays: it was confirmed while the provider could still reach Testudo. Keep the rules that protect your management path in a separate configuration, or apply them on their own first.

## Reading changes made outside Terraform

Every object carries a version. The provider keeps the version it last read and sends it with every update and delete (`If-Match`). If someone changed the object in the meantime, Testudo refuses the write, and nothing is lost on either side. `terraform plan` refreshes first, shows what changed, and the next apply puts back what the configuration says.
