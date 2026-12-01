# New releases go to one node first; the rollout stops after one failure.
data "testudo_cluster_node" "canary" {
  name = "fw3"
}

resource "testudo_rollout_policy" "default" {
  name        = "canary-first"
  canary_node = data.testudo_cluster_node.canary.id
  max_failed  = 1
}
