# Every credential the token may see, and whether each holds a value.
data "testudo_credentials" "all" {}

output "credentials_without_value" {
  value = [for c in data.testudo_credentials.all.items : c.name if !c.value_set]
}
