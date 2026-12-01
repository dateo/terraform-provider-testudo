# Accept a finding of the network checks for a while: this printer is not
# in the inventory yet.
resource "testudo_check_exception" "printer" {
  name    = "lab-printer"
  check   = "unknown-mac"
  subject = "02:00:5e:10:00:77"
  reason  = "In the lab, not in the inventory yet."
  until   = "2027-03-31T00:00:00Z"
}
