# PufferPanel

[![Release](https://img.shields.io/github/release/PufferPanel/PufferPanel.svg?maxAge=3600)](https://github.com/PufferPanel/PufferPanel/releases) 
[![Downloads](https://img.shields.io/github/downloads/PufferPanel/PufferPanel/total.svg?maxAge=3600)](https://github.com/PufferPanel/PufferPanel/releases) 
![Build](https://github.com/PufferPanel/PufferPanel/workflows/Build/badge.svg)

[![PufferPanel logo](https://raw.githubusercontent.com/pufferpanel/www/master/logo-alt.png "PufferPanel")](https://pufferpanel.com)

[Website](https://pufferpanel.com) | [Discord](https://discord.gg/v8dz49e) | [Documentation](https://docs.pufferpanel.com/) | [Translations](https://crowdin.com/project/pufferpanel)

---

## Overview

**PufferPanel** is an open-source, web-based Game Server Management System. It allows you to manage multiple game servers across nodes from a single central panel, manage user permissions, and allocate dedicated server instances.

---

## Installation

### Standard Installation
For official guides on installing, configuring, and updating PufferPanel, please refer to the [Official Documentation](https://docs.pufferpanel.com/en/latest/installing.html).

### Custom Docker Installer (Fork Features)

This fork provides a quick, portable Docker setup.

#### Local Installation
Requirements: **Docker Engine / Desktop** with **Docker Compose v2**.

Run one of the following commands from the repository root:
* **Linux / macOS:** `./install.sh`
* **Windows (PowerShell):** `./install.ps1`

The setup saves configuration, logs, and server data under the `data/` directory and exposes the web interface at `http://localhost:8080`.

The file manager asks before an upload replaces an existing file; creating a new
file never overwrites an existing one.
Both the panel and every remote node must be updated for this protection; older
nodes reject these operations until upgraded. Existing files can still be edited
and saved through the file editor.

TTY commands use the same argument parsing as Docker commands. Use double quotes
around arguments containing spaces; shell operators are not interpreted unless
an explicit shell is invoked, for example `sh -c "command1 && command2"`. The
TTY environment requires a Linux node. Native builds using SQLite require CGO
and a C compiler; without CGO the database upgrade reports an explicit error.

Server backups are stored on their node. Creation and restoration run in the
background; consult the server console for completion or failure. On Linux,
restore validates and extracts the archive into a separate directory before
atomically replacing existing files. Keep an independent backup before
restoring. Automatic retention removes older
automatic backups only after the newest archive passes validation; panel and
remote nodes must be updated together for this protection.

#### Local panel backup and restore (Linux)

The Linux installer has separate options **5** (backup) and **6** (restore).
It lists supported local mounted filesystems and creates a
`pufferpanel-backups` folder on the selected filesystem. Backups are compressed
and encrypted with GnuPG; keep the password separately. Python 3, GnuPG, Docker
and a running Docker daemon are required.

Stop all servers and the panel before either operation, for example from the
repository root:

```sh
docker compose -f deploy/docker-compose.yml stop -t 120 pufferpanel
```

The tool refuses to proceed while the panel, a labeled local server container,
or the separate Docker-node container is running. Stop any other processes
that write the data manually. Select option **5** and choose the destination
and password. Restart the panel separately when the backup has completed.

To restore on another Linux machine, install Docker, Python 3, GnuPG and Git,
attach and mount the storage device, then run the remote installer and choose
option **6**. It downloads the panel checkout if needed. Select the storage
and backup, then enter its password. The tool validates and decrypts into a
temporary directory before installing the data; it refuses to overwrite an
existing `data` directory. Preserve or move that directory yourself first if
necessary. After restoration, use option **2** to build and start the panel.
Use a compatible panel version and review node addresses and credentials on
the new host.

This covers the standard Compose `data` directory and its SQLite panel
database, users, configuration, local server files and existing backups.
It does **not** capture remote nodes, external databases, separately mounted
server directories, Paymenter, Docker volumes, external environment variables,
or external services. Back these up and restore them separately. Customized
panel database or Compose data mounts are rejected rather than silently
producing an incomplete panel backup. Backups and restored files contain
credentials and other sensitive data; protect the storage and the password.

#### Remote Server Setup (Debian / Ubuntu)
For a fresh Debian or Ubuntu server, download and run the automated installation
script. This requires `bash`, `curl`, and working DNS and HTTPS access:

```bash
(
  installer="$(mktemp)" || exit 1
  trap 'rm -f -- "$installer"' EXIT
  if ! curl -fsSL https://raw.githubusercontent.com/Alex11e/pufferpanel/v3/install-remote.sh -o "$installer"; then
    echo "Installer download failed; check DNS and HTTPS connectivity." >&2
    exit 1
  fi
  bash "$installer"
)
```

If curl reports `Could not resolve host: raw.githubusercontent.com`, fix DNS
resolution on the server before retrying. Running a local copy of the script
still requires network access to download the repository and dependencies.

Choose option **8** to install only a separate Docker node. This downloads the
node installer and published daemon image; it does not clone the panel
repository or install/start a panel. Provide the JSON configuration generated
by the panel's node **Deploy** page. The installer supports Debian and Ubuntu,
stores node data under `/opt/pufferpanel-node`, and uses the host Docker socket
(equivalent to root access). To install a node directly without running the
panel installer, download `install-node.sh` from the `v3` branch and run it
with Bash on the node host.

On an existing Linux installation, select **7** in the remote installer for a
combined update. After confirming that backups have been made, it fast-forwards
the `v3` checkout, rebuilds the panel and updates an existing Paymenter to the
image versions specified in the checkout. It offers to install Paymenter if
missing and to configure its local network address afterward. It does not
update remote nodes. If the panel update succeeds but the Paymenter update or
network configuration fails, the installer reports the failure separately.
The existing network address is preserved unless you choose to change it.

#### Paymenter

On Linux, after installing or updating the panel, the installer asks whether to
install Paymenter. For an existing installation it offers update or removal.
Choose option **4** in either Linux installer to manage Paymenter separately,
or run `sudo bash install-paymenter.sh --menu` from the repository root.
The Paymenter installer is not supported on Windows or macOS.

After the first installation, complete the interactive initialization commands
shown on the panel's admin Paymenter page. Paymenter is a separate service,
not part of the panel process. By default it listens only on `127.0.0.1:8081`.
To access it from another device on a trusted local network, run
`sudo bash install-paymenter.sh --network` from the repository root and select
the server's private IPv4 address. Open `http://SERVER-IP:8081` on that device.
The installer menu also offers this setting for an existing installation.
If the address changes, repeat the selection. Restrict port 8081 to trusted
devices with a firewall: HTTP traffic is unencrypted. Configure an HTTPS
reverse proxy or Cloudflare Tunnel for public access.

If the connection is refused, check the selected IP and port, the firewall,
and container status and logs:

```sh
sudo docker compose --project-name pufferpanel-paymenter --env-file /opt/pufferpanel-paymenter/config.env -f deploy/paymenter-compose.yml ps
sudo docker compose --project-name pufferpanel-paymenter --env-file /opt/pufferpanel-paymenter/config.env -f deploy/paymenter-compose.yml logs --tail 100 paymenter database
```

Update pulls the image versions specified in `deploy/paymenter-compose.yml`;
it does not automatically select the latest Paymenter release. It creates a new
application volume so the new image can take effect and retains the old volume.
Back up the database, APP_KEY, configuration and application volume first; check
theme and extension compatibility and the container logs after updating.
Custom files stored only inside the old application volume are not copied.
The last previous volume name is recorded in `config.env`; retaining it does
not roll back database migrations, so restoring a failed upgrade may also
require restoring the database backup.
Removal stops and removes the Paymenter containers, while preserving all data
and volumes. Reinstallation reuses the saved configuration and active volume.

Back up `/opt/pufferpanel-paymenter`, including `config.env` and `state/.env`
(the application key), together with the Compose `app` volume. Do not remove
or regenerate these secrets on an existing installation. This installs
the PufferPanel connection extension as well. In Paymenter, add a server
using the PufferPanel extension and configure the panel HTTPS URL and OAuth
client credentials. Create the client under a dedicated PufferPanel account
with login and `nodes.view` permissions, not an administrator account:
account-level OAuth clients inherit their account's permissions. The connection
test authenticates and reads nodes; automatic server provisioning, suspension
and termination are not implemented. Do not assign this extension to products
expecting automatic provisioning.

#### Separate Docker node (Linux)

The Linux installer offers a separate Docker-node installation. It runs only
the node daemon from the published image, without cloning or starting the
panel. The local installer has option **7**; the remote installer has option
**8**. The node has its own data, logs and deployment credentials. It uses the
host network and Docker socket. Access to that socket is equivalent to root
access on the host; use this only on a trusted machine.

1. In the panel, create a node with the same public host as LocalNode, daemon
   port `8082`, SFTP port `5658`, and a separate allocation range such as
   `20000-29999`. Its private host must be an address the panel container can
   reach on the Docker host. Ensure these ports and the entire allocation
   range do not overlap LocalNode, existing servers, or other host services:
   allocation uniqueness is enforced per node, not across nodes.
2. Open that node's **Deploy** instructions and copy its generated JSON
   configuration. The panel URL in it must be reachable from the host network.
   Keep this file private: it contains the node's credentials.
3. From the repository root, prepare the node directories and save the
   generated configuration as `data/docker-node/config/config.json`:

   ```sh
   export DOCKER_NODE_HOME="$(pwd)/data/docker-node"
   mkdir -p "$DOCKER_NODE_HOME/config" "$DOCKER_NODE_HOME/data" "$DOCKER_NODE_HOME/logs"
   chmod 700 "$DOCKER_NODE_HOME/config"
   # Save the generated JSON as "$DOCKER_NODE_HOME/config/config.json".
   chmod 600 "$DOCKER_NODE_HOME/config/config.json"
   docker compose -f deploy/docker-node-compose.yml up -d
   ```

The generated configuration must use `0.0.0.0:8082` for `web.host` and
`0.0.0.0:5658` for `daemon.sftp.host`. Restrict access to the daemon port with
the host firewall; the panel-to-daemon connection is not automatically
encrypted. This is a separate daemon, not automatic node registration.

---

## Contabo VPS Management

This fork includes an integrated `/contabo` administration page to manage existing Contabo Cloud VPS/VDS instances directly from the panel. *(Note: Contabo Storage VPS products are not supported via their API).*

### Configuration

Configure the following environment variables on your panel container. **Never commit API credentials to the repository or enter them into browser forms.**

```env
PUFFER_CONTABO_CLIENT_ID=<your_client_id>
PUFFER_CONTABO_CLIENT_SECRET=<your_client_secret>
PUFFER_CONTABO_API_USER=<your_api_username>
PUFFER_CONTABO_API_PASSWORD=<your_api_password>

```

### Key Capabilities

* **Power Management:** Start, stop, restart instances.
* **OS Reinstall:** Deploy standard images or custom `.iso`/`.qcow2` images hosted at public HTTPS URLs. *(Warning: Reinstalling erases instance disk data).*
* **Firewall Rules:** Manage firewall configurations. *(Note: Firewall protection may require a paid Contabo add-on; a confirmation prompt will appear before requesting).*
* **Browser SSH:** Requires adding host keys and key files on the Compose host, mounted into the panel config directory (default paths inside container: `/etc/pufferpanel/contabo_ssh_key` and `/etc/pufferpanel/contabo_known_hosts`). Use an unencrypted private key whose matching public key is installed on the VPS. Host keys must strictly match the instance IPs.

### Local VPS networking

HyperVM VPSes use a separate macvtap interface on the Linux node's wired
Ethernet interface. Configure the guest operating system to use DHCP; the
router must allow multiple MAC addresses and have available DHCP leases.
The guest receives a LAN address, not necessarily a separate public IP.

The normal Docker panel update rebuilds the required helper image. Without
additional configuration, the node selects the default IPv4 route's active
wired Ethernet interface, or the only active wired Ethernet interface if the
default route uses Wi-Fi. If there are multiple possible wired interfaces,
set `VPS_LAN_INTERFACE` (for example `enp1s0f0`) in the Compose environment.
The node needs a local Linux Docker daemon, the
`pufferpanel-custom:latest` image, macvtap kernel support and udev-created
`/dev/tap*` devices. Each node needs the same setup. Existing built-in HyperVM
instances switch on their next restart; custom startup scripts are rejected
rather than rewritten.

The existing node-address guest port forwards no longer work; connect to the
guest's DHCP address and guest port instead. Old forward allocations remain
visible and can be released. The browser console and VNC still use the node
address. Linux macvtap normally prevents direct traffic between a guest and
its own node; other devices on the LAN can connect. Guest firewall rules and
router policies still apply. Use the guest console or router's DHCP lease
list to find its address.

### Expanding a HyperVM disk

The VPS overview can expand the existing QCOW2 disk by entering its new total
size in GiB. It cannot shrink disks or expand disks with backing files or
external data files. A running VPS is shut down using ACPI and restarted after
the operation. If shutdown does not complete within two minutes, the disk is
not changed; the guest may still finish shutting down later.

The guest's partition and filesystem do not automatically grow. Expand them
inside the guest using tools appropriate to its operating system, after backing
up important data. The Linux node must have `qemu-img` installed (for example
the `qemu-utils` package on Debian/Ubuntu). The panel Docker image includes it.
Each remote node needs it too.

### HyperVM backups and snapshots

The Backups tab can create a named full backup or a snapshot of a stopped VPS.
Snapshots are full file backups, not live QEMU snapshots. The panel validates
new archives before making them available and displays pending or failed
backups. Restore first validates and extracts into a separate directory, then
atomically replaces the server directory on Linux. Restoring needs enough free
disk space for both copies and a filesystem supporting `RENAME_EXCHANGE`.
Archives containing symbolic links or other unsupported file types are
rejected rather than silently restored incompletely. Close active file
transfers and SFTP sessions before starting a backup or restore; file access
is unavailable while either operation runs. Scheduled server tasks cannot run
during these operations, and a restore cannot start while a task is running.

Automatic backups are enabled by default for newly created VPSes. Existing
VPSes retain their current setting and can enable them on the Backups tab;
an administrator must grant backup permissions to existing owners if needed.
When an automatic backup is due, a running HyperVM guest is shut down via
ACPI, backed up, and restarted. If it does not shut down within two minutes,
the backup fails without forcing it off; the guest may still stop later.
Failed backups are retried on the next hourly check. Keep an independent
off-node backup as well; snapshots stored on the same node are not a substitute.
Update remote nodes along with the panel to support backup status reporting.
If the panel restarts while a VPS container is running, its console may no
longer be connected. In that case automatic shutdown and backup fail safely:
shut down the guest from within its operating system, then start it again from
the panel to reconnect the console.

---

## Community & Support

* Need assistance? Join the conversation on [Discord](https://discord.gg/zr2bamrwyZ).
* Read detailed guides on installation, node management, and security at [docs.pufferpanel.com](https://docs.pufferpanel.com/).

---

## Contributing & AI Policy

* **Translations:** Managed by `Daniyt_th` (assisted by AI). If you catch translation errors, feel free to fork the repository, make corrections, and submit a Pull Request!
* **AI Generated Content Policy:** **We do not accept AI-generated content in any form.** Any pull requests, issue reports, or security advisories suspected to be generated by AI will be rejected.

---

## License & Credits

* Certain JavaScript and CSS dependencies are licensed under MIT, Apache 2.0, or GPL licenses (see header files for details).
* Images and logos are copyrighted by their respective owners.
* Repositories hosted by [packagecloud](https://packagecloud.io).
