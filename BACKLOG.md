# Backlog

Local notes on known, deliberately-deferred work. Not a task tracker --
just reminders so these don't get forgotten before the Registry release.

## Release prerequisites

- [ ] **Generate a GPG signing key.** Needed before publishing to the
      Terraform Registry -- release artifacts (`SHA256SUMS`) must be
      GPG-signed; the public key gets uploaded to the Registry publisher
      account so `terraform init` can verify downloads. Private key goes
      in GitHub Actions secrets for the release workflow.
- [ ] **Create a Terraform Registry publisher account** at
      registry.terraform.io, connected via the `timbaileyjones` GitHub
      account, once the release pipeline (GoReleaser + GitHub Actions +
      the GPG key above) exists.
