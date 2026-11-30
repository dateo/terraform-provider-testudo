# Traffic marked 7 (by a filter rule's mark) takes the path with the
# lowest latency across the fabric.
resource "testudo_path_policy" "voice" {
  name    = "voice"
  mark    = 7
  prefer  = "lowest_latency"
  enabled = true
}
