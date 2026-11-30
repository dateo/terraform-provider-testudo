# No SSH from the guests, whatever port it runs on. source and destination
# are lists of { ref, literal, negate }, like a filter rule's addresses.
resource "testudo_app_rule" "guests_no_ssh" {
  name         = "guests-no-ssh"
  action       = "drop"
  applications = ["ssh"]
  source       = [{ literal = "10.30.0.0/16" }]
  enabled      = true
}
