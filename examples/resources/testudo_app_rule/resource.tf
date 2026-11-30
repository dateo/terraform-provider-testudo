# No SSH from the guests, whatever port it runs on. source and destination
# name hosts, host groups or aliases; source_nets and destination_nets take
# networks.
resource "testudo_app_rule" "guests_no_ssh" {
  name         = "guests-no-ssh"
  action       = "drop"
  applications = ["ssh"]
  source_nets  = ["10.30.0.0/16"]
  enabled      = true
}
