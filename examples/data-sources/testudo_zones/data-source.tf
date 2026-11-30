# Every zone; q filters with the console's query syntax.
data "testudo_zones" "all" {}

output "zone_names" {
  value = data.testudo_zones.all.items[*].name
}
