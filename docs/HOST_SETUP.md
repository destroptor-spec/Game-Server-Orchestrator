# Host Setup Guide

Remote hosts must be Linux systems supported by LinuxGSM.

## Provisioner Account

Create a restricted provisioner account:

```bash
sudo useradd --create-home --shell /bin/bash lgsm-provisioner
sudo mkdir -p /home/lgsm-provisioner/.ssh
sudo chmod 700 /home/lgsm-provisioner/.ssh
sudoedit /home/lgsm-provisioner/.ssh/authorized_keys
sudo chown -R lgsm-provisioner:lgsm-provisioner /home/lgsm-provisioner/.ssh
```

Grant only the sudo permissions needed for package checks, dependency installation, Linux user creation, ownership fixes, and LinuxGSM bootstrap commands.

## Credential References

When adding a host, set `credentialRef` to one of:

- `agent`: use the API process `SSH_AUTH_SOCK`.
- `keyfile:/home/lgsm-gui/.ssh/id_ed25519`: read a private key file.
- `keyenv:LGSMGUI_EDGE01_KEY`: read private key content from an environment variable.
- `passwordenv:LGSMGUI_EDGE01_PASSWORD`: read a password from an environment variable.

Set `LGSMGUI_EXECUTOR=ssh` on the API service to execute against real hosts. The default `dry-run` executor is useful for UI testing and demos.

## LinuxGSM Layout

For managed instances, the GUI expects a per-game Linux user and a unique script name:

```text
/home/cs2server/cs2server
/home/cs2server/serverfiles/
/home/cs2server/lgsm/config-lgsm/cs2server/
```

Unique script names are required for multi-instance hosts because LinuxGSM uses the script name for tmux session identity.

## Import Paths

`scan-lgsm` should be configured to inspect approved paths such as `/home/*/*server`, not the entire filesystem. The scan process runs `details` and inspects `lgsm/config-lgsm/<server>/` to map ports, config paths, backups, and status.
