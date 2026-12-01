# Say what a device of the inventory is when Testudo cannot tell.
resource "testudo_device_class" "printer" {
  name         = "floor1-printer"
  match        = "02:00:5e:10:00:21"
  class        = "printer"
  display_name = "Printer, floor 1"
}
