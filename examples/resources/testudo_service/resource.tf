# A service is a protocol and its ports.
resource "testudo_service" "https" {
  name     = "https"
  protocol = "tcp"
  ports    = ["443"]
}

resource "testudo_service" "app_range" {
  name     = "app-range"
  protocol = "tcp+udp"
  ports    = ["8000-8100"]
}
