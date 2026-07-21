resource "zyxel_ntp" "closet" {
  device  = "closet_switch"
  servers = ["0.pool.ntp.org", "1.pool.ntp.org", "time.google.com"]
}
