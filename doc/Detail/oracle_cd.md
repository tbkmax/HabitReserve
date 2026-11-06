# Oracle application delivery on the existing VM

[`oracle-cd.yml`](../../.github/workflows/oracle-cd.yml) publishes the public and
admin images for application code merges to `main` under immutable `sha-COMMIT` tags. Documentation-only merges skip the image build. It runs
Go tests, vet, module verification, and browser JavaScript tests first. These
routine images go to GHCR; they do not need a GitHub Release or a version tag.
The separate [server release workflow](server_release.md) remains available for
versioned, transferable bundles and fresh Oracle bootstrap.

Production promotion is a manually dispatched job in the `oracle-production`
GitHub environment. It confirms that both images for the requested commit are
in GHCR and labeled with that exact revision, then moves the admin image's
`production` tag. The VM checks that pointer every 15 minutes, pulls both
immutable images by commit, records their digests in `images.env`, restarts only
`app` and `admin`, and checks both HTTPS gateways. The database, network, TLS
files, generated secrets, and Docker volumes stay on the same VM. A failed
health check restores the previous image references and attempts to restart
the previous containers. The failed revision is not retried until another
commit is promoted or the operator clears `cd-failed.sha` after repair.

GitHub Actions reports **promotion**, not completion on the VM. Check the VM's
systemd journal for deployment success or failure. The VM needs outbound GHCR
and OCI Vault access; GitHub-hosted runners need no inbound SSH rule. This
design uses the existing Vault secret and VM instance identity. OCI Run Command
does not support this Ubuntu image.

## One-time installation on the already bootstrapped VM

First merge the CD files to `main`. The VM must have completed bootstrap and
HTTPS activation, and the existing Vault GHCR token must still be valid with
package read access. In PowerShell from this repository checkout, replace the
IP with your VM's address:

```powershell
$vmIp = 'VM_PUBLIC_IP'
scp -i "$HOME/.ssh/habitreserve_oci" deploy/oci/deploy_cd.sh "ubuntu@${vmIp}:/tmp/habitreserve-deploy-cd.sh"
scp -i "$HOME/.ssh/habitreserve_oci" deploy/oci/install_cd.sh "ubuntu@${vmIp}:/tmp/habitreserve-install-cd.sh"
ssh -i "$HOME/.ssh/habitreserve_oci" "ubuntu@$vmIp" 'sudo bash /tmp/habitreserve-install-cd.sh tbkmax/go_server_template'
```

The install sets up a root-owned systemd timer; it does not replace the VM or
deploy a candidate immediately. Verify it over SSH:

```bash
sudo systemctl status habitreserve-cd.timer
sudo systemctl list-timers habitreserve-cd.timer
```

The timer starts a check about two minutes after boot and at each quarter hour.
Before the first promotion, its journal can show that no
`production` tag exists. That is expected. Remove the two temporary files from
`/tmp` after installation if desired.

## Future CI/CD routine

1. Work on a branch and open a pull request. Let `pull-request-ci.yml` pass;
   review its security and recovery results before merging. Protect `main` with
   the pull request CI checks required so direct pushes cannot bypass them.
2. Merge the application change to `main`. Wait for **Oracle application CD → candidate** to pass.
   Copy the full 40-character commit SHA from that run or the merged commit.
3. Review migrations and check a recent verified off-host database backup.
   Forward-only migrations may make a container rollback insufficient; use
   [database backup and recovery](database_backup_and_recovery.md) for schema
   changes. Configure required reviewers and a `main` branch restriction on
   the GitHub environment `oracle-production`.
4. Open **Actions → Oracle application CD → Run workflow** on `main`. Enter the
   candidate commit SHA and `DEPLOY`. Approve the environment deployment if
   GitHub requests it.
5. Within about 15 minutes, inspect the VM:

   ```bash
   sudo journalctl -u habitreserve-cd.service -n 100 --no-pager
   sudo cat /opt/habitreserve/cd-applied.sha
   sudo habitreserve-compose ps
   sudo curl --cacert /opt/habitreserve/admin-tls/tls.crt https://localhost/health
   sudo curl --cacert /opt/habitreserve/admin-tls/tls.crt https://localhost:8444/health
   ```

On the first deployment, confirm the admin login JavaScript loads and log in
with the owner credentials. Rotate the owner password if it was ever placed in
a URL, browser history, log, or chat.

For an urgent rollback, run the promotion job with an earlier passing commit
whose candidate images still exist in GHCR. Check migration compatibility
first; restoring old images cannot undo an applied database migration. If the
VM marked a revision failed, promote a different commit or repair the cause,
remove `/opt/habitreserve/cd-failed.sha`, and run
`sudo systemctl start habitreserve-cd.service` to retry. The `cd-previous-images.env`
file retains the prior references for inspection.

This CD updates only the Go public and admin images. Changes to Compose,
Nginx, PostgreSQL, base proxy images, TLS, OCI networking, or bootstrap scripts
need a separate reviewed maintenance procedure. The `oracle-bootstrap.yml`
workflow remains one-time provisioning, and `oracle-teardown.yml` remains
destructive deletion; neither belongs in the normal application update cycle.
Use [Oracle configure domain](oracle_configure_domain.md) for hostname and HTTPS
configuration on the existing VM. It updates the hostname read by CD health
checks and takes the same VM deployment lock.
