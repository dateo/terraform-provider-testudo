# Two entries of the device inventory are the same device; the merged one
# shows the name of the second. The ids come from the inventory.
resource "testudo_device_merge" "core" {
  name    = "core-sw1"
  devices = ["0b7e5c52-58a7-4c3a-9a51-6f1d6b1c0a01", "0b7e5c52-58a7-4c3a-9a51-6f1d6b1c0a02"]
  choices = { name = "0b7e5c52-58a7-4c3a-9a51-6f1d6b1c0a02" }
}
