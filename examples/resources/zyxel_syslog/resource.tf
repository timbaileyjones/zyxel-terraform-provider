resource "zyxel_syslog" "closet" {
  device  = "closet_switch"
  enabled = true

  server {
    address = "192.0.2.1"
    level   = 6
  }
}
