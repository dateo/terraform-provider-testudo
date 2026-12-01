# A known device, by its hardware address.
resource "testudo_nac_endpoint" "lobby_camera" {
  name = "lobby-camera"
  mac  = "02:00:5e:10:00:99"
  note = "camera in the lobby"
}
