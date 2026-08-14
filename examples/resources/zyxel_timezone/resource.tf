resource "zyxel_timezone" "closet" {
  device          = "closet_switch"
  offset          = -500
  daylight_saving = true
}
