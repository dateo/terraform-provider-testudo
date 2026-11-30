# What the load balancer listens on: HTTPS in the DMZ zone.
resource "testudo_lb_service" "web" {
  name         = "web"
  mode         = "proxy"
  protocol     = "https"
  port         = 443
  zone         = testudo_zone.dmz.id
  default_pool = testudo_lb_backend_pool.app.id
  enabled      = true
}
