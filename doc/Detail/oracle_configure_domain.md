# Configure a domain on the existing Oracle VM

Use **Actions → Oracle configure domain** (`oracle-configure-domain.yml`) after
the VM has completed bootstrap. This supports the existing localhost deployment,
an initial public-domain deployment waiting for activation, and a later hostname
change. No teardown, application rebuild, or bootstrap rerun is required.

## Before the first run

1. Buy the domain and select one canonical hostname, such as `app.example.com`.
   Add its Cloudflare **DNS-only** A record pointing to the existing VM's public
   IPv4. Remove conflicting AAAA records. Both the runner and VM check that DNS
   resolves only to that IP. Cloudflare proxy mode needs a separate trusted
   client-IP configuration and is not enabled by this workflow.
2. Merge the workflow and helper scripts to `main`. Create the GitHub environment
   **`oracle-domain`**, restrict it to `main`, and configure required reviewers
   if available. The workflow executes reviewed repository code as root on the VM.
3. Keep the existing five `TF_VAR_*` OCI API credential secrets. The same identity
   needs read access to the existing bootstrap state object, instance/VNIC/subnet
   reads, and security-list update access. The bootstrap IAM policy already grants
   these. `OCI_COMPARTMENT_OCID` can override the existing default compartment.
4. Configure the two SSH secrets below in the `oracle-domain` environment.

| Secret | Value |
| --- | --- |
| `OCI_DOMAIN_SSH_PRIVATE_KEY` | Complete unencrypted OpenSSH private key authorized for `ubuntu` on this VM. This is separate from the OCI API signing key. |
| `OCI_DOMAIN_SSH_KNOWN_HOSTS` | A verified host public-key line using the alias `habitreserve-domain-vm`, as shown below. |

Use a dedicated SSH key for this workflow. Generate it locally with `ssh-keygen
-t ed25519 -f <new-key-file>`, entering an empty passphrase for noninteractive
Actions use. Over your existing trusted operator SSH connection, append its
**public** `.pub` line to `/home/ubuntu/.ssh/authorized_keys`; preserve existing
keys. The private key goes only into the environment secret. Ubuntu must retain
the bootstrap's passwordless sudo access. This grants the workflow administrative
access, so protect the environment and rotate/revoke this dedicated key when needed.

Over that same verified operator connection, read:

```bash
sudo cat /etc/ssh/ssh_host_ed25519_key.pub
```

If the output starts with `ssh-ed25519 AAAA...`, save the following line as
`OCI_DOMAIN_SSH_KNOWN_HOSTS` (replace `AAAA...` with the actual public key):

```text
habitreserve-domain-vm ssh-ed25519 AAAA...
```

Do not obtain trust by blindly running `ssh-keyscan` from the new workflow.
Strict host-key checking is mandatory. The runner temporarily receives only
its own IPv4 `/32` SSH ingress; the existing operator's ingress is preserved.

## Run the workflow

Dispatch **Oracle configure domain** from `main` with:

- `instance_ocid`: the existing instance ID from the bootstrap summary.
- `public_host`: the hostname without scheme, port, or path. If blank, the
  workflow uses the repository/environment `HABITRESERVE_PUBLIC_HOST` variable
  (or same-named secret). It rejects unset values and `localhost`.
- `confirmation`: `CONFIGURE DOMAIN`.

Setting `HABITRESERVE_PUBLIC_HOST` alone does not change the VM. This workflow
applies it to the existing deployment; `oracle-bootstrap.yml` consumes it only
when provisioning a new one. `oracle-cd.yml` continues to deploy application
images using the configuration stored on the VM.

Expect brief public downtime during issuance, app recreation, and the renewal
test. The admin gateway retains its separate localhost certificate and SSH tunnel.
Changing `WEBAUTHN_RP_ID` makes passkeys registered for the old hostname unusable
on the new hostname. Plan password/recovery access and passkey enrollment before
changing a domain with existing users; the workflow does not migrate passkeys.

## What it changes

The runner checks the requested VM against the existing Terraform state and its
live VNIC/subnet. It adds only missing TCP 80/443 ingress and its temporary TCP 22
rule, using OCI ETags to preserve concurrent changes. It never replaces the VM.

Over pinned SSH, the VM script takes the same deployment lock as CD, plus the
activation lock, and pauses the certificate timer. It saves root-only backups,
obtains a Let's Encrypt certificate with standalone Certbot, updates `.env` and
`bootstrap.json`, copies the certificate through `tls-init`, and recreates only
the public app and proxy. The hostname in `bootstrap.json` is also what existing
CD uses for its public health check.

It installs renewal hooks, runs `certbot renew --cert-name habitreserve --dry-run`,
checks both public and admin HTTPS health and the HTTP redirect, then enables
`certbot.timer`. The runner checks the public domain from outside Oracle. Renewal
briefly stops the public proxy; its post-hook restarts it after success or failure.

The maintenance workflow intentionally owns these post-bootstrap network changes
through the OCI API. It reads the original Terraform state for identity, but does
not rewrite state or cloud-init metadata. This is deliberate drift from an original
localhost bootstrap. Do not apply the original bootstrap configuration to reconcile
it; the existing create-only guard remains in place. A future general infrastructure
maintenance workflow must incorporate the current web ingress. Teardown still
uses the original resource IDs and remains a separate destructive operation.

## Verification and recovery

After a successful run, open `https://<hostname>` and test login, passkeys, timer
actions, and reconnect. Verify the desktop app uses the new HTTPS origin. The
workflow tests health and renewal, not account login. Over operator SSH:

```bash
sudo habitreserve-compose ps
sudo systemctl list-timers certbot.timer
sudo journalctl -u habitreserve-cd.service -n 50 --no-pager
```

On a VM-side activation failure, the script attempts to restore the previous
hostname settings, certificate files, Certbot lineage/hooks, proxy state, and
timer state. Backups under `/opt/habitreserve/domain-backups/` contain secrets;
keep them root-only and out of artifacts and Git. The database is not changed.
If interrupted or rollback fails, `domain.pending` records the backup. A rerun
first attempts recovery under the same lock. Do not delete that marker to bypass
recovery. If the lock is busy, wait for CD, activation, or the prior attempt to
finish. An external runner health-check failure after a successful VM change
leaves that new configuration in place for diagnosis.

The cleanup step always attempts to remove just the runner's temporary SSH rule.
HTTP/HTTPS remain open after any attempt; this allows certificate validation and
safe retries even if the SSH connection was lost after the VM committed. A forced
cancellation or OCI outage can prevent cleanup. In that case, use the OCI Console
to remove only the rule described as `habitreserve-domain-RUN_ID-ATTEMPT:ssh`
from the security list printed in the run log. Preserve the operator rule and web
ingress. If reverting to private-only access, deliberately remove public 80/443
after restoring the localhost configuration.

Local automated checks use mocked OCI/Certbot/Compose calls and temporary files:

```text
python -m unittest discover -s deploy/oci -p 'test_domain*.py'
```

The OCI SDK integration test requires `oci==2.186.0`; the workflow and PR CI
install it in an isolated environment. Live certificate issuance, network access,
and browser login still require the configured production run.
