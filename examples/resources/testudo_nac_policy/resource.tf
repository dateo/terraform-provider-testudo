# Give the IoT role (testudo_nac_role.iot from its example).
resource "testudo_nac_policy" "iot" {
  name   = "iot-devices"
  result = "role"
  role   = testudo_nac_role.iot.id
}
