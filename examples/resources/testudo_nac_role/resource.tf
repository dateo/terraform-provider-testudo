# A network access role: devices that get it land in the IoT zone.
resource "testudo_zone" "iot" {
  name           = "iot"
  default_action = "drop"
}

resource "testudo_nac_role" "iot" {
  name            = "iot"
  zone            = testudo_zone.iot.id
  session_timeout = "8h"
}
