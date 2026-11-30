# A named set of countries (ISO codes) for rules' locations.
resource "testudo_geo_region" "dach" {
  name      = "dach"
  countries = ["DE", "AT", "CH"]
}
