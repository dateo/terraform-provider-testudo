# Changelog

All notable changes to this provider are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/).

## Unreleased

- Relicensed under Apache-2.0; releases up to v0.2.0 stay under MPL-2.0.
- Built from Testudo's API schema at `59232fd`.

### Breaking changes

- `testudo_access_policy`: an access policy is a workflow now. `users`, `groups`, `everyone`, `max_duration`, `requires_approval` and `requires_mfa` are gone; `steps` (at least a `who` step first and a `grant` step last) takes their place, with `second_factor`, `approval`, `time`, `device`, `from` and `signed_in_through` steps in between. Rewrite the policy's configuration before you upgrade; Testudo migrated the objects themselves.
- `testudo_gateway`: `weight` is read-only. Gateways of one group and the same `priority` share the traffic equally; a higher priority is a backup tier.

### Added

- Wi-Fi: `testudo_wifi_radio`, `testudo_wifi_network` and `testudo_wifi_roaming_group`, with their data sources. A network's passphrase is a credential of type `psk`; `passphrase` is not an attribute.
- Access workflows: `testudo_holiday_calendar` (for `time` steps), `testudo_mdm_connection` (Intune or Jamf, for `device` steps; the client secret is a credential) and `testudo_sign_in_settings` (list: `testudo_sign_in_settings_list`), with their data sources.
- SNMP inventory: `testudo_snmp_profile`, `testudo_network_device` and `testudo_infra_discovery`, with their data sources, now that Testudo can update and delete SNMP profiles (dateo/testudo#46). A profile's version is `snmp_version`.
- Data sources only: `testudo_mobile_device` and `testudo_device_certificate` (and their lists). Phones are paired from the Testudo app and device certificates come from a captive portal; Testudo refuses to create either.
- New attributes of existing kinds: `testudo_access_resource` (`targets`, `pauses_standing`), `testudo_bridge` (`filter_ports`), `testudo_captive_portal` (`hostname`, `tls_port`, `certificate`, `onboard`, sign-in method `sso`), `testudo_node_settings` (mobile push and VPN), `testudo_role` (`require_mfa`), `testudo_wg_peer` (`mobile_device`), `testudo_wg_tunnel` (`group_resources`), and alias type `geoip`.

### Changed

- The generator no longer has the `matches` override in `kinds.yaml`: Testudo's schema describes a filter rule's `from_addresses`, `to_addresses` and `services` as `{ref, literal, negate}` objects itself (dateo/testudo#39). The attributes are unchanged.

## 0.2.0 (2026-12-01)

It manages every kind of Testudo's model but those listed below, built from Testudo's API schema at `5c1b122`. No private key, pre-shared key or password reaches Terraform state: secrets are write-only arguments or live in credentials.

Not in this release: `testudo_snmp_profile`, `testudo_network_device` and `testudo_infra_discovery`, until Testudo can update and delete SNMP profiles (dateo/testudo#46, #35); `testudo_wall_display`; and `testudo_api_token`, since a token may not create or change tokens.

### Added

- Firewall and NAT kinds: resources `testudo_host`, `testudo_host_group`, `testudo_service`, `testudo_service_group`, `testudo_geo_region`, `testudo_nat_rule` and `testudo_firewall_policy`, each with a data source by `id` or `name` and a list data source. Filter rules can now name hosts, host groups, services and service groups that Terraform manages.
- Network kinds: resources `testudo_interface`, `testudo_vlan`, `testudo_bond`, `testudo_bridge`, `testudo_vrf`, `testudo_gateway`, `testudo_route` and `testudo_policy_route`, each with a data source by `id` or `name` and a list data source. Routes and policy routes need `gateway` or `gateway_group`, not both, which `terraform validate` already checks.
- VPN kinds: resources `testudo_wg_tunnel`, `testudo_wg_peer` and `testudo_ipsec_tunnel` with their data sources. No private or preshared key reaches Terraform: a tunnel's key is made on the node when it is created (only its `public_key` is in state), a peer is known by its public key, an IPsec tunnel names a credential that holds its pre-shared key, and the names of Testudo's secret-store entries (`key_ref`, `preshared_ref`) are not attributes. Updates leave them as Testudo holds them.
- `testudo_credential` with its data sources. The value is write-only (`value_wo`, Terraform 1.11 or later): it goes to Testudo's secret store when the credential is created, and by `PUT /credentials/{id}/value` when `value_wo_version` changes; it is never in state or plan. `value_set` and `set_at` show whether and when it was set. IPsec tunnels can now be managed from Terraform alone.
- Services kinds: resources `testudo_dhcp_scope` (with reservations, by host or by address), `testudo_dns_resolver` (with domain forwards), `testudo_dns_record`, `testudo_ntp_service` and `testudo_router_advert`, each with a data source by `id` or `name` and a list data source.
- Identity and access kinds: resources `testudo_role`, `testudo_group`, `testudo_user` and `testudo_access_resource`, `testudo_access_policy`, with their data sources. A local user's password is write-only (`password_wo`, Terraform 1.11 or later), set by `POST /users/{id}/password` after the create and when `password_wo_version` changes. There is no `testudo_api_token` resource: Testudo does not let an API token create or change tokens.
- Routing and WAN kinds: `testudo_bgp_neighbor`, `testudo_ospf_area`, `testudo_path_policy`, `testudo_dhcp_relay`, `testudo_dhcpv6_client`, `testudo_pppoe` (list: `testudo_pppoe_sessions`), `testudo_dynamic_dns` (list: `testudo_dynamic_dns_entries`; the API's `provider` is `dns_provider`, a name Terraform reserves), `testudo_xdp_filter` and `testudo_app_rule`, with their data sources. BGP session secrets and PPPoE passwords are credentials; the old inline fields are hidden.
- Load balancer and PKI kinds: `testudo_lb_backend_pool` (backends and a health check), `testudo_lb_service`, `testudo_lb_router` and `testudo_middleware`, and `testudo_certificate_authority`, with their data sources.
- `testudo_certificate`: issued by Testudo's own authority (`source = "internal_ca"`, via `POST /pki/issue`), imported with its private key (`source = "import"`, via `POST /pki/import`; the key is write-only, `key_pem_wo`, Terraform 1.11 or later), or obtained by ACME. The private key and its secret-store entry never reach state; changing the domains, the source or an imported chain replaces the certificate.
- AAA and NAC kinds: `testudo_ldap_directory`, `testudo_oidc_provider`, `testudo_saml_provider`, `testudo_radius_server`, `testudo_radius_client`, `testudo_radius_accounting` (list: `testudo_radius_accounting_configs`), `testudo_tacacs_server`, `testudo_nac_role`, `testudo_nac_policy`, `testudo_nac_scope`, `testudo_nac_endpoint`, `testudo_captive_portal` and `testudo_voucher_batch` (the API's `count` is `voucher_count`, a name Terraform reserves), with their data sources. Bind passwords and shared secrets are credentials; the old inline fields are hidden. An OIDC provider's client secret is write-only (`secret_wo`, Terraform 1.11 or later): it goes to the node by `POST /oidc/client-secret`, only the name of its entry reaches the provider object and never state, and raising `secret_wo_version` stores a new one.
- Security and intelligence kinds: `testudo_ips_policy`, `testudo_ips_rule_source`, `testudo_intel_source`, `testudo_check_exception`, `testudo_policy_set` (with its rules) and `testudo_policy_set_instance`, with their data sources. A rule or intelligence source's `token` is a secret Testudo holds and not an attribute; a source that needs a key names a credential.
- Infrastructure kinds: `testudo_snmp_agent`, `testudo_snmp_user`, `testudo_scan_schedule`, `testudo_log_export`, `testudo_firmware_baseline`, `testudo_device_class`, `testudo_device_merge`, `testudo_wireless_controller` and `testudo_fence_device`, with their data sources. SNMP passwords, the controller's and the fence device's passwords are credentials; the old inline fields are hidden. `testudo_snmp_profile`, `testudo_network_device` and `testudo_infra_discovery` follow once Testudo can update and delete SNMP profiles (dateo/testudo#46).
- Cluster and settings kinds: resources `testudo_node_settings` (list: `testudo_node_settings_list`), `testudo_nac_settings` (`testudo_nac_settings_list`), `testudo_access_settings` (`testudo_access_settings_list`), `testudo_rollout_policy` and `testudo_ai_endpoint`, with their data sources. The node settings' Sentry DSN, Guacamole password and MaxMind licence key are credentials; the old inline fields are hidden.
- Data sources only, by design: `testudo_site`, `testudo_cluster_node`, `testudo_ha_pair` and `testudo_fabric` (with their lists), since a wrong apply or destroy would change a cluster's membership or failover, and `testudo_data_defaults` (list: `testudo_data_defaults_list`), the ledger Testudo keeps itself.

### Development

- Generator: `data_source_only` in `kinds.yaml` serves a kind as data sources only.
- `scripts/testenv.sh up` refuses while the test target is running, since replacing it invalidates the token of a test run that is using it. `up --force` replaces it.

## 0.1.0 (2026-11-30)

The first release. It manages zones, aliases and filter rules of a Testudo firewall, built from Testudo's API schema at `5c1b122`.

### Added

- Resources `testudo_zone`, `testudo_alias` and `testudo_filter_rule`, with import by id. Each has a data source that looks up one object by `id` or `name` (`testudo_zone`, `testudo_alias`, `testudo_filter_rule`), and one that lists objects with an optional query (`testudo_zones`, `testudo_aliases`, `testudo_filter_rules`).
- `testudo_filter_rule`: `from_addresses`, `to_addresses` and `services` are lists of `{ ref, literal, negate }`, the form Testudo stores them in (its schema still describes them as id lists, dateo/testudo#39).
- Commit-confirm: every create, update and delete is applied and confirmed straight away. Writes are serialized inside the provider. The provider confirms only its own pending change (by index), waits with backoff (1 s up to 15 s, bounded by `timeouts`) while another actor's change is pending, and leaves Testudo's 60 s rollback as the safety net. See the guide *Commit-confirm: how changes reach the firewall*.
- Error reporting: Testudo's field errors appear at the attribute; conflicts list the changed fields; objects still in use list who uses them; failed stages and failed confirms say what was rolled back.
- Provider configuration: `endpoint`, `token`, `ca_cert_pem`, `insecure` and `timeout`, with the environment variables `TESTUDO_ENDPOINT`, `TESTUDO_TOKEN` and `TESTUDO_INSECURE`. The provider checks the token against `/api/v1/whoami` when it starts.
- Retries on `503 not_leader`/`no_quorum` and on connection errors (writes only when the connection was never made).

### Development

- Generator (`internal/gen`, run by `go generate ./...`): resources and data sources for the kinds in `kinds.yaml`, generated from `api/openapi.json`. `scripts/sync-schema.sh <ref>` updates the schema from Testudo.
- `scripts/testenv.sh up|down|env|logs`: a Testudo at the `api/SOURCE` commit in a container, for the acceptance tests (`make testacc`).
- `scripts/release-local.sh`: builds, signs and publishes a release from the machine that holds the release key.
