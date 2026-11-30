# The rules that drop traffic.
data "testudo_filter_rules" "drops" {
  q = "action:drop"
}
