# Closes the time steps of access workflows on public holidays in Bavaria and
# over the company's own closing days; one Saturday shift is opened.
resource "testudo_holiday_calendar" "bavaria" {
  name    = "bavaria"
  regions = ["DE-BY"]
  closed  = ["2026-12-23..2027-01-02"]
  open    = ["2026-12-12 06:00-14:00"]
}
