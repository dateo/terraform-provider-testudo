# A node of the cluster, by name. Nodes are not managed by Terraform: they
# join and leave in Testudo's console. Use the id for references, such as
# a fence device's node, and node:<id> for a scope.
data "testudo_cluster_node" "fw1" {
  name = "fw1"
}

output "fw1_scope" {
  value = "node:${data.testudo_cluster_node.fw1.id}"
}
