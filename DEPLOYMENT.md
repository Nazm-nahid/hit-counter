# Deploying hit-counter to a GCP VM

Push to `main` → GitHub Actions builds the image → Docker Hub → the VM pulls it and restarts.

This repo is public: keep real IPs, emails, project IDs, tokens and keys out of this file.

## Progress

| # | Step | Status |
|---|---|---|
| 0 | Confirm account, project and billing | Done (2026-12-29) |
| 1 | Create the deploy SSH key | Done (2026-12-29) |
| 2 | Enable the Compute Engine API | Done (2026-12-29) |
| 3 | Create the VM | Done (2026-12-29) |
| 4 | Make the external IP static | Done (2026-12-29) |
| 5 | Open port 8080 | Done (2026-12-29) |
| 6 | Install Docker on the VM | Done (2026-12-29) |
| 7 | Add GitHub variables and secret | Not started |
| 8 | Deploy through GitHub Actions | Not started |

## Placeholders

| Name | Meaning |
|---|---|
| `<ACCOUNT>` | Personal Google account (never a work account) |
| `<PROJECT>` | Personal GCP project ID |
| `<VM_IP>` | The VM's external IP |

Every `gcloud` command names the account and project, so it cannot fall back to another login.

## 0. Confirm account, project and billing

```sh
gcloud auth list
gcloud projects list --account <ACCOUNT>
```

Billing must be enabled on the project.

## 1. Create the deploy SSH key (Mac)

```sh
ssh-keygen -t ed25519 -N "" -C deploy -f ~/.ssh/hit-counter-deploy
```

## 2. Enable the Compute Engine API

```sh
gcloud services enable compute.googleapis.com --account <ACCOUNT> --project <PROJECT>
```

## 3. Create the VM

`nahid-practice` in Mumbai (`asia-south1-a`). The first attempt, in `us-central1`, failed because
the project already had 8 VMs there, which is the per-region quota. This region is not in the free tier.

x86/64, because the image is built for amd64. It has no service account, because the app does not call Google APIs.

```sh
echo "deploy:$(cat ~/.ssh/hit-counter-deploy.pub)" > /tmp/hit-counter-ssh-keys
gcloud compute instances create nahid-practice --zone asia-south1-a \
  --machine-type e2-micro \
  --image-family ubuntu-2404-lts-amd64 --image-project ubuntu-os-cloud \
  --boot-disk-size 10GB --boot-disk-type pd-standard \
  --tags hit-counter --no-service-account --no-scopes \
  --metadata-from-file ssh-keys=/tmp/hit-counter-ssh-keys \
  --account <ACCOUNT> --project <PROJECT>
```

## 4. Make the external IP static

Without this, the IP can change when the VM stops and starts, which breaks the deploy job.
This reserves the address the VM already has. It is billed while reserved, even when unattached.

```sh
gcloud compute addresses create hit-counter-ip --addresses <VM_IP> --region asia-south1 \
  --account <ACCOUNT> --project <PROJECT>
```

## 5. Open port 8080

Public, over plain HTTP. Use `<your-ip>/32` as the source range to restrict it.
Port 22 is normally opened by the default network's `default-allow-ssh` rule.

```sh
gcloud compute firewall-rules create allow-hit-counter \
  --allow tcp:8080 --source-ranges 0.0.0.0/0 --target-tags hit-counter \
  --account <ACCOUNT> --project <PROJECT>
```

## 6. Install Docker on the VM

```sh
ssh -i ~/.ssh/hit-counter-deploy deploy@<VM_IP>
curl -fsSL https://get.docker.com | sudo sh
```

## 7. Add GitHub variables and secret

In the repo: Settings → Secrets and variables → Actions. Set `VM_HOST` last, because it switches the deploy job on.
`DOCKERHUB_USERNAME` and `DOCKERHUB_TOKEN` are already set, for the build job.

| Tab | Name | What it is |
|---|---|---|
| Secrets | `VM_SSH_KEY` | Private key GitHub uses to log in to the VM |
| Variables | `VM_USER` | Login name on the VM |
| Variables | `VM_HOST_KEY` | The VM's public key, so GitHub can check it reached the real VM |
| Variables | `VM_HOST` | The VM's external IP |

Run these on the Mac to get each value:

```sh
# VM_HOST
gcloud compute instances describe nahid-practice --zone asia-south1-a \
  --format 'value(networkInterfaces[0].accessConfigs[0].natIP)' \
  --account <ACCOUNT> --project <PROJECT>

# VM_USER (the name in the SSH key added in step 3)
ssh -i ~/.ssh/hit-counter-deploy deploy@<VM_IP> whoami

# VM_HOST_KEY (copy the whole line)
ssh -i ~/.ssh/hit-counter-deploy deploy@<VM_IP> "cut -d' ' -f1,2 /etc/ssh/ssh_host_ed25519_key.pub"

# VM_SSH_KEY (copies the private key to the clipboard without printing it)
pbcopy < ~/.ssh/hit-counter-deploy
```

## 8. Deploy through GitHub Actions

Push to `main`, or use Actions → Docker → Run workflow → `main`. After the image is pushed, the `deploy` job:

1. Copies `deploy/docker-compose.yml` and `deploy/deploy.sh` to `~/hit-counter` on the VM.
2. Creates `~/hit-counter/.env` with a random Postgres password, on the first run only.
3. Logs in to Docker Hub for the pull only (the image is private), then restarts the app.
4. Waits for the app to answer, and prints its logs if it does not.

Check it with `curl http://<VM_IP>:8080/hits`.

## Updating Postgres

Deploys never update Postgres. Run this on the VM now and then for security fixes. It restarts the
database for a few seconds and keeps the data, which is in the `db-data` volume.

```sh
cd ~/hit-counter && sudo docker compose pull db && sudo docker compose up -d
```

## Removing everything

Deletes the VM and its database.

```sh
gcloud compute instances delete nahid-practice --zone asia-south1-a --account <ACCOUNT> --project <PROJECT>
gcloud compute addresses delete hit-counter-ip --region asia-south1 --account <ACCOUNT> --project <PROJECT>
gcloud compute firewall-rules delete allow-hit-counter --account <ACCOUNT> --project <PROJECT>
```
