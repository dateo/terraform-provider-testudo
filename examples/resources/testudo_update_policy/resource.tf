# Stable releases from the vendor's source, installed by themselves on
# weekend nights; the box reboots into a new image in that window.
resource "testudo_update_policy" "weekend" {
  name         = "weekend-nights"
  channel      = "stable"
  source       = "https://releases.example.org/testudo"
  window_days  = ["sat", "sun"]
  window_from  = "02:00"
  window_to    = "05:00"
  window_tz    = "Europe/Berlin"
  auto_install = true
  reboot       = "in_window"
}

# A lab node stays on one version, from a mirror on a stick.
resource "testudo_update_policy" "lab" {
  name    = "lab-pinned"
  scope   = "node:${testudo_cluster_node.lab.id}"
  channel = "1.4.2"
  source  = "file:///media/releases"
  reboot  = "manual"
}
