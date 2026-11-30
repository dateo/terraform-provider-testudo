# Twenty vouchers for the guest portal (testudo_captive_portal.guests from
# its example), each good for a day.
resource "testudo_voucher_batch" "event" {
  name          = "event"
  portal        = testudo_captive_portal.guests.id
  voucher_count = 20
  duration      = "24h"
}
