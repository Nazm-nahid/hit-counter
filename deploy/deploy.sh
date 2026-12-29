#!/usr/bin/env bash
# Runs on the VM. Usage: deploy.sh <dockerhub-username> < dockerhub-token
set -euo pipefail
cd "$(dirname "$0")"
user=$1

# Created once: Postgres keeps the password from its first start.
if [ ! -f .env ]; then
  (umask 077; printf 'DOCKERHUB_USERNAME=%s\nPOSTGRES_PASSWORD=%s\n' \
    "$user" "$(openssl rand -hex 24)" > .env)
fi

# Log in through a temporary config, so the token does not stay on the VM.
config=$(mktemp -d)
trap 'sudo rm -rf "$config"' EXIT
sudo DOCKER_CONFIG="$config" docker login -u "$user" --password-stdin
# Only the app: "up" downloads Postgres if it is missing, and never updates it.
sudo DOCKER_CONFIG="$config" docker compose pull --quiet api
sudo docker compose up -d

# Requests / (a 404) because calling /hits would add to the counter.
if ! curl -sS -o /dev/null --retry 15 --retry-delay 2 --retry-all-errors http://localhost:8080/; then
  sudo docker compose logs --tail 50 api
  exit 1
fi
echo "hit-counter is up"
