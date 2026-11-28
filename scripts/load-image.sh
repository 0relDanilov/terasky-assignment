#!/usr/bin/env bash
# Build the app image locally and load it into the kind nodes, tagged exactly
# as an environment's values file expects. Used for the local run so the
# cluster doesn't have to pull from GHCR.
#   usage: scripts/load-image.sh [dev|staging|production]
set -euo pipefail
ENV="${1:-dev}"
cd "$(dirname "$0")/.."
REPO=$(sed -nE 's/^  repository: (.*)/\1/p' charts/nodes-api/values.yaml)
TAG=$(sed -nE 's/^  tag: "(.*)"/\1/p' "charts/nodes-api/values-${ENV}.yaml")
echo "building ${REPO}:${TAG}"
docker build -t "${REPO}:${TAG}" app
kind load docker-image "${REPO}:${TAG}" --name terasky
