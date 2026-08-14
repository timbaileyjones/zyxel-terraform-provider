resource "zyxel_vlan" "lab" {
  device  = "closet_switch"
  vlan_id = 4090
  name    = "tf-lab"
}
