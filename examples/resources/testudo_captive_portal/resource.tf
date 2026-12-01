# A guest portal: guests sign in with a voucher or accept the terms.
resource "testudo_zone" "guest" {
  name           = "guest"
  default_action = "drop"
}

resource "testudo_captive_portal" "guests" {
  name     = "guests"
  zones    = [testudo_zone.guest.id]
  methods  = ["vouchers", "terms"]
  title    = "Welcome"
  terms    = "Be nice."
  duration = "8h"
}
