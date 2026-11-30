# Requests for app.example.org go to the app pool. TLS ends here, so the
# router names a certificate.
variable "app_certificate_id" {
  type = string
}

resource "testudo_lb_router" "app" {
  name        = "app"
  service     = testudo_lb_service.web.id
  pool        = testudo_lb_backend_pool.app.id
  tls         = "terminate"
  certificate = var.app_certificate_id
  hosts       = ["app.example.org"]
  middlewares = [testudo_middleware.compress.id]
  enabled     = true
}
