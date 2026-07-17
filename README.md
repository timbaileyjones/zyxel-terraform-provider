# zyxel-terraform-provider

A [Terraform](https://www.terraform.io/) provider for managing Zyxel managed
switches, starting with the **Zyxel XMG1915-18EP** (16-Port 2.5G PoE++
Compliant Managed Network Switch).

## Goal

Enable declarative, version-controlled configuration of Zyxel managed
network switches via Terraform — VLANs, port settings, PoE
allocation, link aggregation, and other switch-level configuration that is
otherwise managed through the device's web UI or CLI.

The initial target device is the XMG1915-18EP, with an eye toward
supporting similar Zyxel managed switch models where the underlying
management API/CLI is compatible or close enough to share provider code.

## Status

Early scaffolding — no released functionality yet.
