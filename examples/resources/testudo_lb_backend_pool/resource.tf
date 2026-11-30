# Two application servers behind the load balancer, checked over HTTP.
resource "testudo_lb_backend_pool" "app" {
  name      = "app"
  algorithm = "weighted_round_robin"
  backends = [
    { address = "10.40.0.11:8080", weight = 2 },
    { address = "10.40.0.12:8080", weight = 1 },
  ]
  health_check = {
    type     = "http"
    path     = "/healthz"
    interval = "10s"
  }
}
