terraform {
  required_providers {
    zyxel = {
      source = "timbaileyjones/zyxel"
    }
  }
}

provider "zyxel" {
  device {
    name     = "closet_switch"
    host     = "192.168.1.10"
    username = "admin"
    password = var.closet_switch_password
  }
}

variable "closet_switch_password" {
  type      = string
  sensitive = true
}
