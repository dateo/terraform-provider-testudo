# Where network access control applies, and how strictly: here the IoT
# zone, first only watched (monitor), later enforced.
resource "testudo_nac_scope" "iot" {
  name         = "iot-zone"
  applies      = "zone"
  zone         = testudo_zone.iot.id
  mode         = "monitor"
  default_role = testudo_nac_role.iot.id
}
