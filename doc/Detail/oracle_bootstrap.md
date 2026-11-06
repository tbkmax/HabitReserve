# Oracle Always Free: one-time bootstrap

Use [Oracle Always Free bootstrap](../../.github/workflows/oracle-bootstrap.yml)
from GitHub Actions. It runs **only manually**. The `iam-plan`/`iam-apply`
operations manage the VM's Vault access in a separate Terraform state;
`plan`/`bootstrap` manage the six VM/network resources. `iam-apply` requires
`IAM`, and `bootstrap` requires `BOOTSTRAP`, in the confirmation input. Local
commands below only validate or plan. Neither OCI CLI nor GitHub CLI is required.

## What this creates

- One `VM.Standard.E2.1.Micro` (AMD64, 1 GB memory) with a 50 GB balanced boot
  volume in your home region, `us-phoenix-1`. A 2 GB swap file shares that disk.
- One VCN, public subnet, internet gateway, route table and explicit security
  list. The default `localhost` mode allows inbound SSH **only from your /32**.
  PostgreSQL, admin, and metrics have no public ingress.
- Docker and the existing v0.0.1 public service, private admin, PostgreSQL,
  proxies and TLS helper. Monitoring services are not started on this small VM.
  No application source is rebuilt. The release bundle is verified and its
  five required image digests are used instead of mutable image tags.
- Root-only runtime credentials generated on the VM. A private GHCR token is
  fetched from OCI Vault for initial pulls, then its temporary Docker login is
  removed. Only the secret OCID enters Terraform/cloud-init.

The compartment and state bucket already exist and are **not** recreated:

| Setting | Value |
| --- | --- |
| Compartment | `HabitReserve-compartment` |
| Compartment OCID | `ocid1.compartment.oc1..aaaaaaaahwwxgrgfykaxbw7pm6jzsri5zlz5lnfnzehnuu3hed2vyi2hbgaq` |
| State bucket | `terraform-state-bucket` |
| Namespace | `axqexnzoiwqp` |
| State object | `habitreserve/bootstrap/terraform.tfstate` |
| OCI user/group | `github-actions-svc` / `github-actions-svc-group` |

The existing release is **linux/amd64**. A1 has more resources but is Arm and
cannot natively run it. The configuration therefore fixes AMD Micro and never
falls back to a paid VM. Oracle currently documents two free AMD Micro VMs,
200 GB combined boot/block storage, and an A1 allowance of 1,500 OCPU-hours /
9,000 GB-hours monthly (equivalent to 2 OCPUs / 12 GB). These allowances are
**tenancy-wide**; check remaining quota before bootstrap. Terraform enforces
the home region and this deployment's
footprint, but cannot promise zero billing for other resources in your account.
See [Oracle's current Always Free limits](https://docs.oracle.com/en-us/iaas/Content/FreeTier/freetier_topic-Always_Free_Resources.htm).

This is suitable for testing the deployment process. Small memory/CPU limits
can constrain load, and Oracle can reclaim idle free instances. No load
balancer, managed database, NAT gateway or extra disk is created. Capacity
errors are failures, never a reason to automatically select a paid shape.

## 1. Finish Console identity and state setup

Check these in the Oracle Console:

1. `github-actions-svc` belongs to `github-actions-svc-group`; its uploaded API
   public key matches `TF_VAR_FINGERPRINT` and `TF_VAR_PRIVATE_KEY` in GitHub.
2. The state bucket is **private**, in Phoenix. Enable versioning for recovery;
   manage old versions within your free storage allowance. Do not set a retention
   rule that prevents overwriting state or deleting the state lock object.
3. Review `github-actions-tf-policy`. The policy's name alone grants no access.
   The following statements cover this deployment, using the correct identity
   domain prefix if your group is outside the default domain:

```text
Allow group github-actions-svc-group to inspect tenancies in tenancy
Allow group github-actions-svc-group to read instance-images in tenancy
Allow group github-actions-svc-group to manage instance-family in compartment HabitReserve-compartment
Allow group github-actions-svc-group to manage volume-family in compartment HabitReserve-compartment
Allow group github-actions-svc-group to manage virtual-network-family in compartment HabitReserve-compartment
Allow group github-actions-svc-group to read buckets in compartment HabitReserve-compartment
Allow group github-actions-svc-group to manage objects in compartment HabitReserve-compartment where target.bucket.name = 'terraform-state-bucket'
Allow group github-actions-svc-group to manage dynamic-groups in tenancy
Allow group github-actions-svc-group to manage policies in compartment HabitReserve-compartment
```

If the bucket belongs to a different compartment, adjust the two bucket
statements to its actual compartment. The IAM management grants let the
dedicated `iam-apply` operation create and later remove its named dynamic
group and one-secret policy. These credentials can manage other dynamic groups
and policies within the stated scopes; the workflow plan guards restrict its
own actions, not the underlying OCI identity.
A tenancy-level policy is needed for the tenancy-scoped statements. This
workflow does not create IAM users, ordinary groups, compartments or buckets.
It uses Terraform's native
[OCI backend and object locking](https://developer.hashicorp.com/terraform/language/backend/oci),
so **Customer Secret Keys / S3 access keys are not required**.

## 2. Keep GHCR images private with Vault

The repository and releases can remain private. Actions uses its short-lived
`GITHUB_TOKEN` to fetch the release assets through the GitHub API. That token
never goes to the VM. Container downloads use a separate read-only token:

1. In GitHub, create a **classic personal access token** with `read:packages`.
   Its owning account must have read access to this repository's GHCR packages.
   Authorize organization SSO if applicable. Use a finite expiry. Avoid write
   or delete scopes; a dedicated account can limit which packages it can read.
   See [GitHub container registry authentication](https://docs.github.com/en/packages/working-with-a-github-packages-registry/working-with-the-container-registry#authenticating-to-the-container-registry).
2. In the OCI Console in **Phoenix**, create a regular Vault (not a Virtual
   Private Vault), a **software-protected symmetric AES encryption key**, and
   a secret named, for example, `habitreserve-ghcr-read-token` in
   `HabitReserve-compartment`. Select plaintext input and put **only the token**
   in the secret. Record the **secret OCID**, not the vault/key OCID. These use
   the documented free Vault allowances; avoid paid vault/key options.
3. Run `iam-plan` and review the proposed dynamic group
   `habitreserve-bootstrap-instances`, with this matching rule:

```text
instance.compartment.id = 'ocid1.compartment.oc1..aaaaaaaahwwxgrgfykaxbw7pm6jzsri5zlz5lnfnzehnuu3hed2vyi2hbgaq'
```

4. Run `iam-apply` with confirmation `IAM`. It creates that dynamic group and
   the policy limited to `OCI_GHCR_SECRET_OCID`. The runner's secret-read
   permission remains a prerequisite:

```text
Allow group github-actions-svc-group to read secret-bundles in compartment HabitReserve-compartment where target.secret.id = 'SECRET_OCID'
```

The runner policy permits image preflight; the Terraform-managed dynamic-group
policy permits the VM's initial pull through instance principals. The VM
receives **no OCI API key**. IAM matching-rule propagation can take about an
hour. If the VM already exists and cloud-init failed at Vault secret retrieval,
run `iam-plan`/`iam-apply`, wait for propagation, then run
`sudo bash /opt/habitreserve/bootstrap.sh` over SSH. Do not rerun the VM
bootstrap workflow against the existing instance. See
[Oracle secret access policies](https://docs.oracle.com/en-us/iaas/Content/Identity/Reference/keypolicyreference.htm).

The Python OCI SDK is installed in isolated environments on the runner/VM only;
the OCI CLI is never installed. For future manual pulls, retrieve the current
Vault token again with `registry_login.py` and an isolated `DOCKER_CONFIG`;
the ordinary containers keep running when the token expires.

## 3. GitHub settings

Keep the five existing **repository secrets** exactly as named:

| Secret | Content |
| --- | --- |
| `TF_VAR_TENANCY_OCID` | Tenancy OCID |
| `TF_VAR_USER_OCID` | `github-actions-svc` user OCID |
| `TF_VAR_FINGERPRINT` | Uploaded OCI API signing key fingerprint |
| `TF_VAR_PRIVATE_KEY` | Complete unencrypted PEM API private key, including BEGIN/END lines and real newlines |
| `TF_VAR_REGION` | `us-phoenix-1` |

The workflow explicitly maps these names to OCI's environment variables.
The uppercase GitHub secret names are not automatic Terraform variable bindings.

Add these under **Settings → Secrets and variables → Actions → Variables**:

The workflow also accepts these settings under **Secrets**, so existing entries
there can stay. If the same name exists in both places, the **variable takes
precedence**. Keep the five OCI API credential settings above under Secrets.

| Repository variable | Value |
| --- | --- |
| `OCI_SSH_PUBLIC_KEY` | One complete OpenSSH public-key line, usually `ssh-ed25519 ...` |
| `OCI_SSH_ALLOWED_CIDR` | Your internet connection's public IPv4 plus `/32` |
| `HABITRESERVE_ADMIN_EMAIL` | Email address for the initial private admin owner |
| `OCI_GHCR_SECRET_OCID` | Vault secret OCID from step 2 |
| `GHCR_USERNAME` | GitHub username owning the package-read token, e.g. `tbkmax` |

Optional variables: `OCI_COMPARTMENT_OCID` overrides the supplied compartment;
`OCI_AVAILABILITY_DOMAIN` chooses a full AD name; `OCI_IMAGE_OCID` pins a compatible
Ubuntu 24.04 **AMD64** platform image; `HABITRESERVE_PUBLIC_HOST` selects a domain
you own. Leave it unset for this first test. The Oracle identity sign-in URL is
**not** an application hostname.

Create the GitHub environment **`oracle-bootstrap`**, optionally with required
reviewers and a deployment branch restriction. Repository secrets/variables
remain available to the job. Nothing triggers on push, release, or a schedule.

### Get your operator IP and SSH public key (Windows Command Prompt)

```bat
curl.exe -4 https://api4.ipify.org
if not exist "%USERPROFILE%\.ssh" mkdir "%USERPROFILE%\.ssh"
ssh-keygen -t ed25519 -f "%USERPROFILE%\.ssh\habitreserve_oci" -C "HabitReserve operator"
type "%USERPROFILE%\.ssh\habitreserve_oci.pub"
```

Append `/32` to the IP for `OCI_SSH_ALLOWED_CIDR`. Set a passphrase on the SSH key.
If the named file already exists, do not overwrite it. The `.pub` file is the
GitHub variable; the file **without `.pub` stays on your computer**. It is not
your OCI API signing key and must not replace `TF_VAR_PRIVATE_KEY`.

If your ISP/VPN changes your IP, the old /32 will no longer permit SSH. Change
the existing SSH ingress rule in the OCI Console and the GitHub variable;
record/reconcile this deliberate infrastructure change in a later maintenance
workflow. This bootstrap refuses to perform infrastructure updates.

## 4. Run the manual workflow

Merge/push these files to the default branch so GitHub exposes `workflow_dispatch`.
Open **Actions → Oracle Always Free bootstrap → Run workflow**.

1. Run `iam-plan`, review the dynamic group and one-secret policy, then run
   `iam-apply` with confirmation `IAM`. Wait for IAM membership propagation.
2. Run `plan` with release tag `v0.0.1`. It verifies the private release
   checksums, authenticates to GHCR through Vault, checks AMD64 image manifests,
   discovers the regional Ubuntu image and a Micro-compatible AD, and plans.
3. Review the log: expect **six resource creates**, one Micro VM, 50 GB balanced
   boot storage, and only your /32 on TCP 22 in default mode. Data-source reads
   are expected. The existing state bucket and Vault secret are not resources
   created by this plan. Plan locks/unlocks the state bucket but applies no
   compute/network resources.
4. Run again with `operation=bootstrap`, the same tag and `confirmation=BOOTSTRAP`.
   It re-plans and applies that exact saved plan in the same job. It will not
   apply updates, replacements, destruction, unknown resource types, or a
   second instance. A partial network-only failure may be retried.

The summary reports the public IP and instance/image OCIDs. The public IP is
ephemeral but normally stays attached for the lifetime of this VM. **Terraform
success means provisioning succeeded; cloud-init may still be running or may
fail independently.** Application readiness is checked next over SSH.

The ordinary bootstrap configuration has `prevent_destroy` and preserves its
boot disk on termination. These are protection against an accidental
replacement, not an independent backup. The separate, manually dispatched
[Oracle bootstrap teardown](../../.github/workflows/oracle-teardown.yml) uses
the original state and a deletion-only guard; see the teardown section below.
Do not delete state or change workspaces to bypass the bootstrap guard.

## 5. Verify the tunnel-only deployment

Replace `VM_PUBLIC_IP` with the workflow output. In Command Prompt:

```bat
ssh -i "%USERPROFILE%\.ssh\habitreserve_oci" -L 443:127.0.0.1:443 -L 8444:127.0.0.1:8444 ubuntu@VM_PUBLIC_IP
```

In PowerShell, use the matching private key explicitly:

```powershell
ssh -i "$HOME/.ssh/habitreserve_oci" -L 443:127.0.0.1:443 -L 8444:127.0.0.1:8444 ubuntu@VM_PUBLIC_IP
```

If SSH says `Permission denied (publickey)`, confirm that the public key in
`habitreserve_oci.pub` is the same key saved as `OCI_SSH_PUBLIC_KEY` when this
VM was created. Changing that GitHub variable later does not update an existing
VM's authorized key.

Verify the SSH host identity on first connection, and keep this session open.
On the VM:

```bash
sudo cloud-init status --wait
sudo test -f /opt/habitreserve/activation.complete
sudo habitreserve-compose ps
sudo curl --cacert /opt/habitreserve/admin-tls/tls.crt https://localhost/health
sudo cat /opt/habitreserve/owner.env
```

Save the generated owner credentials in your password manager. After confirming
login you can remove `owner.env`; runtime services do not use it. Never paste it
into logs, chat, state or the repository. PostgreSQL/JWT secrets stay in
`/opt/habitreserve/.env` (root-only) and must be retained for recovery.

For trusted local HTTPS, copy **only the public certificate** out through SSH
(run in a second Command Prompt window):

```bat
ssh -i "%USERPROFILE%\.ssh\habitreserve_oci" ubuntu@VM_PUBLIC_IP "sudo cat /opt/habitreserve/admin-tls/tls.crt" > habitreserve-localhost.crt
certutil -user -addstore Root habitreserve-localhost.crt
```

This explicitly trusts this bootstrap's self-signed localhost certificate in
your current Windows user's trust store. Inspect its SHA-256 fingerprint over
your verified SSH connection first (`sudo openssl x509 -in
/opt/habitreserve/admin-tls/tls.crt -noout -fingerprint -sha256`) and compare to
the downloaded certificate. Some browsers manage a separate trust store.
Remove the certificate from Trusted Root Certification Authorities when this
test installation is retired. The test certificate expires after one year;
its renewal is a manual maintenance task, not ACME.

Open **https://localhost** and **https://localhost:8444/login**. Local port 443
must be free. Test registration/passkeys, sign-in, timer actions and reconnect,
and owner login. Public TCP 80/443 remain closed in Oracle in this mode; a raw
VM IP is not a substitute for the WebAuthn origin. The public and admin proxies
retain their separate networks and trusted-proxy boundaries.

## Optional: a public domain at initial bootstrap

If you choose a domain before the first run, set `HABITRESERVE_PUBLIC_HOST` to a
hostname you control, without `https://`, ports or paths. Terraform opens 80/443
and starts only the private/core services until DNS is ready. Point the DNS A
record at the VM, remove conflicting AAAA records, and run over SSH:

```bash
sudo /opt/habitreserve/activate.sh VM_PUBLIC_IP
```

It checks DNS, obtains a Let's Encrypt certificate, starts the public proxy,
checks HTTPS health and installs renewal hooks. Standalone ACME renewal briefly
stops the public proxy; the post-hook starts it even when renewal fails. Admin
continues using its separate localhost certificate over the SSH tunnel. Verify
renewal with `sudo certbot renew --dry-run`.

Changing an already-created localhost deployment to a domain is a separate
maintenance change (hostname/origin, firewall and TLS), not a bootstrap rerun.
Use the [Oracle configure domain workflow](oracle_configure_domain.md) to perform
that change on the existing VM. It can also finish activation for a new VM once
the DNS record is ready.

## Complete deletion of this bootstrap

The separate [Oracle bootstrap teardown](../../.github/workflows/oracle-teardown.yml)
is a manually dispatched, destructive workflow. It deletes the VM and its
PostgreSQL data, the attached 50 GB boot volume, the VCN/subnet/gateway/routes/
security list, the dynamic group and policy **if created by `iam-apply`**, and
all versions of the two Terraform state objects and old lock objects. It does
not delete the pre-existing state bucket, Vault secret/key, compartment,
operator API user, policies that grant the runner access, GitHub releases or
repository secrets. A manually created dynamic group or policy is outside its
Terraform state and must be removed separately.

Before deletion, export any database or other data you need using
[database backup and recovery](database_backup_and_recovery.md). This workflow
does not make a backup. Push the new workflow to the default branch and, if
desired, configure a protected GitHub environment named `oracle-teardown` with
required reviewers. Open **Actions → Oracle bootstrap teardown → Run workflow**.
Enter the exact `instance_ocid` reported by the original bootstrap run and
type `DELETE HABITRESERVE` as confirmation. The workflow compares that OCID
with Terraform state, checks every planned delete against the six bootstrap
resource addresses, captures the VM's boot-volume OCID, destroys those
resources, deletes the preserved boot volume, destroys only IAM resources in
its separate state, verifies both states are empty, then purges their object
versions. It never deletes the state bucket or Vault secret.

On success, verify in OCI that the instance is terminated, its boot volume is
absent, and the `habitreserve` VCN is absent. A terminated instance record can
remain visible temporarily. If the workflow fails partway through, inspect
the failing step before rerunning it. A boot volume left by a partial failure
must be checked in OCI before deleting the remaining state or retrying.

## Local validation and planning only

From the repository root, with Terraform 1.16.x and Python 3.12+:

```powershell
terraform -chdir=deploy/oci init -backend=false
terraform -chdir=deploy/oci fmt -check
terraform -chdir=deploy/oci validate
terraform -chdir=deploy/oci test
python -m unittest discover -s deploy/oci -p 'test_*.py'
terraform -chdir=deploy/oci/iam init -backend=false -lockfile=readonly
terraform -chdir=deploy/oci/iam fmt -check
terraform -chdir=deploy/oci/iam validate
python -m unittest discover -s deploy/oci/iam -p 'test_*.py'
terraform -chdir=deploy/oci/teardown init -backend=false -lockfile=readonly
terraform -chdir=deploy/oci/teardown fmt -check
terraform -chdir=deploy/oci/teardown validate
```

The Terraform tests use a **mock provider and `command=plan` only**. They need
neither credentials nor a live tenancy. Provider download requires internet.
The provider lockfile is checked in for consistent Windows/Linux validation.
The teardown Python tests also require the pinned OCI SDK (`oci==2.186.0`);
the GitHub workflow installs it before running those tests. Never run a local
destroy command against this state.

Authentication environment names differ between the OCI state backend and the
OCI provider. The backend (and our registry helper) uses `OCI_user_ocid`,
`OCI_fingerprint`, and `OCI_private_key_path`; the provider uses
`TF_VAR_user_ocid`, `TF_VAR_fingerprint`, and `TF_VAR_private_key_path` (or
uppercase `OCI_USER_OCID`, `OCI_FINGERPRINT`, and `OCI_PRIVATE_KEY_PATH`).
The workflow exports the lowercase backend names and `TF_VAR_*` provider names
from the same secrets and temporary key file. Windows environment names are
case-insensitive, but Linux runner names are case-sensitive.

When intentionally updating provider locks, include the GitHub runner and both
Windows Terraform architectures so read-only initialization can also validate
the unpacked provider package on each platform:

```powershell
terraform -chdir=deploy/oci providers lock -platform=linux_amd64 -platform=windows_386 -platform=windows_amd64
```

Review and commit `deploy/oci/.terraform.lock.hcl`. This command downloads and
verifies provider packages; it does not provision infrastructure. Keep the
workflow's `-lockfile=readonly` check enabled.

For an actual local OCI plan, copy `deploy/oci/terraform.tfvars.example` to
`deploy/oci/terraform.tfvars` and fill it in. For the private release, download
these three assets through your signed-in browser into one local directory:
`SHA256SUMS`, `image-digests.txt`, `habitreserve-deploy-v0.0.1.tar.gz`. Then:

```powershell
python deploy/oci/prepare_release.py --assets-dir C:/path/to/downloaded-assets
$env:OCI_tenancy_ocid = 'YOUR_TENANCY_OCID'
$env:OCI_user_ocid = 'YOUR_SERVICE_USER_OCID'
$env:OCI_fingerprint = 'YOUR_API_KEY_FINGERPRINT'
$env:OCI_private_key_path = 'C:/path/to/oci-api-key.pem'
$env:OCI_region = 'us-phoenix-1'
terraform -chdir=deploy/oci init -reconfigure -lockfile=readonly
terraform -chdir=deploy/oci plan -out=bootstrap.tfplan -lock-timeout=5m
terraform -chdir=deploy/oci show bootstrap.tfplan
```

There is deliberately **no local apply command**. The release helper can also
use a `GITHUB_TOKEN` environment variable with repository contents-read access;
the browser-download option avoids needing another token or CLI. Local planning
without `--check-images` does not verify registry access; Actions does that
before it plans/applies. State, real tfvars, generated inputs and plans are
ignored by Git. Do not commit them or share them as ordinary artifacts.

## Troubleshooting and completion boundary

- **Provider "did not find a proper configuration for user" after Vault works:**
  use the updated workflow that exports `TF_VAR_*` provider credentials as well
  as the backend's lowercase names. Existing GitHub secret names stay unchanged.
- **Supply one OpenSSH public key line:** `OCI_SSH_PUBLIC_KEY` must contain the
  text inside the SSH `.pub` file, normally beginning `ssh-ed25519 AAAA...`.
  It is not the OCI API key, a private SSH key, a path, or a fingerprint. The
  updated Terraform configuration trims surrounding whitespace, including the
  normal trailing CRLF from a Windows file, but rejects multiple key lines.
  If the value exists in both GitHub Variables and Secrets, Variables wins.
- **Cached provider does not match lockfile checksums:** the lock must include
  the runner's platform-specific package checksum. Run the multi-platform
  `providers lock` command above, commit and push the updated lockfile, then
  start a new manual workflow run from that commit. Rerunning an older run uses
  its older lockfile. Do not remove the lockfile or disable checksum checking.
- **Could not read key / invalid `TF_VAR_PRIVATE_KEY`:** update the GitHub
  repository secret with the complete contents of the OCI **API signing private
  key** downloaded/generated for `github-actions-svc`. Include the
  `-----BEGIN PRIVATE KEY-----` / `-----END PRIVATE KEY-----` lines (or the
  `RSA PRIVATE KEY` equivalents). Do not enter its local filename/path, the
  public key, a fingerprint, the VM SSH key, or a base64-wrapped file. The key
  must be unencrypted and match the public API key uploaded to that OCI user
  and `TF_VAR_FINGERPRINT`. The workflow accepts normal multiline PEM text and
  single-line text with escaped newlines. It never prints the key. If the
  private half was lost, add a new API key pair in the OCI Console and update
  both the private-key and fingerprint secrets; the public key cannot recreate it.

- **404 release download locally:** expected for a private repository without
  authentication. Use downloaded browser assets locally; Actions uses its token.
- **Missing `TF_VAR_ssh_public_key`:** this reads `OCI_SSH_PUBLIC_KEY` in GitHub.
  Older workflow versions read only Variables. With settings stored as Secrets,
  push the updated workflow that accepts either location and start a new manual
  run from that branch; rerunning the old failed run uses its old workflow.
- **GHCR denied:** check the PAT's package access/expiry and username, and Vault
  read policies. The runner validates before provisioning. On the VM, check
  dynamic group membership/policy propagation. No broad registry token belongs
  in Terraform variables, cloud-init or GitHub logs.
- **NotAuthorizedOrNotFound:** check compartment, home region and IAM policy
  statements. The policy name alone does not prove access.
- **Out of host capacity:** retry later, or choose an AD that actually offers
  Micro. Do not switch to a paid shape. Terraform discovers advertised shape
  availability, not live physical capacity.
- **VM exists but app failed:** use `sudo cloud-init status --long`,
  `sudo tail -n 100 /var/log/cloud-init-output.log`, and `sudo habitreserve-compose
  logs --tail 100`. The workflow refuses to update an existing instance. After
  correcting the underlying error, an incomplete bootstrap can be retried with
  `sudo bash /opt/habitreserve/bootstrap.sh`; it preserves generated secrets and
  extracted release configuration. If owner creation succeeded immediately
  before a crash without its marker, inspect the account first; never reset it
  automatically. If core bootstrap completed but HTTPS activation failed, rerun
  `activate.sh` instead. If retrying returns immediately with no output, check
  its exit code with `echo $?`, then check the lock with
  `sudo flock -n /opt/habitreserve/bootstrap.lock true; echo $?` (zero means
  unlocked). Existing VMs retain the script copy installed at launch. Never
  delete `pgdata` to fix bootstrap.
- **SSH timeout:** verify your current public IP/32, key, OCI ingress and that
  cloud-init has booted. Runner SSH is unnecessary; GitHub never opens SSH to itself.

This bootstrap does not configure off-host database backup or alert delivery.
For ongoing application updates on this VM, install
[Oracle application CD](oracle_cd.md). Before storing important data, complete
[database backup and recovery](database_backup_and_recovery.md). Both destructive
execution gates stay false. The state bucket holds infrastructure state, **not**
database backups. Preserve the runtime secrets separately and test recovery.
