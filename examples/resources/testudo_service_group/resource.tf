resource "testudo_service_group" "web" {
  name    = "web"
  members = [testudo_service.https.id, testudo_service.app_range.id]
}
