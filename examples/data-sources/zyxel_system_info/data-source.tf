data "zyxel_system_info" "closet" {
  device = "closet_switch"
}

output "closet_switch_model" {
  value = data.zyxel_system_info.closet.product_model
}
