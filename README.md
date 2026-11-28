# nodes-api: a Kubernetes delivery reference implementation

A small Go service (`/health`, `/nodes`, `/metrics`) delivered to **dev, staging and production** on a Kubernetes cluster that this repo creates itself, with GitOps (Argo CD), a GitHub Actions pipeline, least-privilege RBAC and a hardened runtime.

The goal is not a full platform. The goal is a small, correct setup where every choice can be explained. Real command outputs from my run are in [docs/demo.md](docs/demo.md).

## Contents
- [Architecture](#architecture)
- [Cluster choice and how I ran it](#cluster-choice-and-how-i-ran-it)
- [Prerequisites](#prerequisites)
- [Deploy step by step](#deploy-step-by-step)
- [Repository structure](#repository-structure)
- [The application](#the-application)
- [CI/CD: pipeline, image tags, promotion, updates, rollback](#cicd)
- [Security](#security)
- [Observability](#observability)
- [Assumptions](#assumptions) · [Trade-offs](#trade-offs) · [Known limitations](#known-limitations) · [Production recommendations](#production-recommendations)
- [Decisions (ADRs)](docs/adr/) · [How this was built](#how-this-was-built)

## Architecture

```mermaid
flowchart LR
  dev([Developer]) -->|pull request| repo[(GitHub repo)]
  repo -->|on PR| ci["CI: go vet, go test,<br/>helm lint, build, Trivy"]
  repo -->|on push to main| cd["CI: build, Trivy,<br/>push image:SHA"]
  cd -->|image:SHA| ghcr[(ghcr.io)]
  cd -->|commit new tag to<br/>values-dev.yaml| repo
  promote["promote workflow<br/>(PR: copy tag up)"] -->|PR| repo

  subgraph laptop["Laptop: Colima VM (Docker)"]
    subgraph kind["kind cluster, created by Terraform"]
      api["API server<br/>127.0.0.1 only"]
      argo["Argo CD<br/>(installed by Terraform/Helm)"]
      subgraph ns["namespaces (PSA: restricted)"]
        d["dev<br/>auto-sync"]
        s["staging<br/>manual sync"]
        p["production<br/>manual sync, PDB"]
      end
    end
  end

  argo -->|watches main| repo
  argo -->|applies Helm chart| d & s & p
  d & s & p -->|"get/list nodes<br/>(ClusterRole)"| api
  ghcr -.->|pull| d & s & p
```

The flow in one sentence: **CI builds an image tagged with the Git SHA and writes that tag into Git; Argo CD makes the cluster match Git.** Nobody runs `kubectl apply` or `helm upgrade` against an environment.

## Cluster choice and how I ran it

**kind** (Kubernetes in Docker), self-managed and local: 1 control-plane and 2 worker nodes, so `/nodes` shows several nodes. Terraform creates it with the community `tehcyx/kind` provider and installs Argo CD with the `hashicorp/helm` provider. Why: [ADR-002](docs/adr/002-local-self-managed-cluster.md).

How I actually ran it (differences from a "normal" setup):
- Machine: MacBook Pro 2017 (Intel, amd64), 16 GB RAM, macOS Ventura 13.7. Docker Desktop no longer supports Ventura, so the Docker engine runs in a **Colima** VM (Apple Virtualization.framework, 3 CPU / 8 GB).
- Tools were installed as official release binaries into `~/.local/bin` (no Homebrew on this machine).
- The `kubernetes` API server listens on `127.0.0.1` only (kind's default).
- The cluster pulls the image from GHCR (public package, pushed by CI). For an offline run, `scripts/load-image.sh <env>` builds the image locally and `kind load`s it with the tag that environment expects; with `imagePullPolicy: IfNotPresent` the nodes then use the preloaded image.
- Versions: Kubernetes v1.37.0 (kindest/node pinned by digest), Argo CD v3.6.3 (chart 10.20.0), Go 1.27, Terraform 1.17, Helm 4.3.

## Prerequisites
Docker (Docker Desktop or Colima), `terraform` ≥ 1.9, `kind`, `kubectl`, `helm`, `go` (only for running tests), and about 6 GB of free RAM.

## Deploy step by step

```bash
# 0. Docker engine (macOS without Docker Desktop)
colima start --vm-type vz --cpu 3 --memory 8

# 1. Cluster + Argo CD (Terraform). Writes the kubeconfig to ~/.kube/config.
cd infra/terraform
terraform init
terraform apply
cd ../..
kubectl get nodes                       # 1 control-plane, 2 workers

# 2. (Only if offline) preload images; normally the nodes pull them from GHCR
# scripts/load-image.sh dev   # likewise staging, production

# 3. Environments: namespaces + one Argo CD Application per environment
kubectl apply -f gitops/namespaces.yaml
kubectl apply -f gitops/apps/

# 4. dev syncs by itself. staging and production are manual:
kubectl -n argocd port-forward svc/argocd-server 8443:443 &
#    open https://localhost:8443, user "admin", password:
kubectl -n argocd get secret argocd-initial-admin-secret -o jsonpath='{.data.password}' | base64 -d
#    then click SYNC on nodes-api-staging and nodes-api-production
#    (or: kubectl -n argocd patch application nodes-api-staging --type merge \
#           -p '{"operation":{"sync":{}}}')

# 5. Try it
kubectl -n production port-forward svc/nodes-api 8080:80 &
curl -s localhost:8080/health
curl -s localhost:8080/nodes
curl -s localhost:8080/metrics | grep http_requests_total

# Tear down
cd infra/terraform && terraform destroy
```

## Repository structure

```
app/                       Go service, unit tests, Dockerfile
charts/nodes-api/          Helm chart (one chart for all environments)
  values.yaml              shared defaults
  values-dev.yaml          per-env: image tag, replicas, resources, log level
  values-staging.yaml
  values-production.yaml
gitops/
  namespaces.yaml          dev / staging / production, Pod Security "restricted"
  apps/                    one Argo CD Application per environment
infra/terraform/           kind cluster + Argo CD (Helm provider)
scripts/load-image.sh      local run: build + kind load with the env's tag
.github/workflows/
  ci.yaml                  PR checks; on main: build, scan, push, bump dev
  promote.yaml             manual: open a PR that promotes a tag one env up
docs/                      ADRs, demo outputs
```

**Environment structure.** One chart, three values files, three namespaces, three Argo CD Applications. Environments differ only in values (tag, replicas, resources, log level, PDB), so "what is different in production" is a short diff you can review.

| | dev | staging | production |
|---|---|---|---|
| Replicas | 1 | 2 | 3 |
| Resources (req / limit) | 50m, 64Mi / 200m, 128Mi | same as dev | 100m, 128Mi / 500m, 256Mi |
| Log level | debug | info | info |
| PodDisruptionBudget | no | no | minAvailable 2 |
| Argo CD sync | automated (prune + selfHeal) | manual | manual |

## The application

| Endpoint | What it returns |
|---|---|
| `GET /health` | `{"status":"ok"}`. Used by liveness and readiness probes. It does not call the Kubernetes API on purpose: if the API server is slow, restarting every pod would not help. |
| `GET /nodes` | Every node: name, roles, Ready, kubelet version, internal IP, and `"current": true` on the node running this pod. Returns 502 with a JSON error if the API is unreachable (client timeout 5 s). |
| `GET /metrics` | Prometheus metrics: `http_requests_total{route,method,code}`, `http_request_duration_seconds{route,method}`, plus Go runtime metrics. |

**How the pod knows its node:** the Downward API injects `spec.nodeName` into the `NODE_NAME` environment variable. The app compares each node's name with it.

**How it authenticates:** `rest.InClusterConfig()` reads the ServiceAccount token mounted into the pod. Outside a cluster it falls back to `~/.kube/config`, so it can run on a laptop.

Other details: JSON logs (`log/slog`, one line per request); graceful shutdown on SIGTERM (stop accepting, drain for up to 10 s); HTTP server timeouts against slow clients; unit tests with client-go's fake clientset (`cd app && go test ./...`).

<a id="cicd"></a>
## CI/CD

### Pipeline (`.github/workflows/ci.yaml`)
| Trigger | Jobs |
|---|---|
| Pull request | `go vet`, `go test -race`, **govulncheck**, `helm lint` for each environment, `docker build`, **Trivy** image scan (fails on HIGH or CRITICAL, fixed vulnerabilities only) |
| Push to `main` (app or pipeline changes) | the same checks, then push `ghcr.io/<owner>/nodes-api:<sha>`, then commit the new tag into `values-dev.yaml` |

Every third-party action is pinned to a commit SHA, not a moving tag. Trivy is installed as a pinned binary with its checksum verified. The job token is read-only by default; only the jobs or workflows that need it get `packages: write` or `contents: write`.

### Image tagging
- Tag = the **short Git SHA** of the commit that was built. It is unique per commit and traceable (tag → commit → code and PR). It is not immutable: GHCR doesn't enforce tag immutability, so a re-run could push a different image under the same tag. The fix is to deploy by digest (see production recommendations).
- **Never `latest`**: it is mutable, so you can't tell what's running and can't roll back to "the previous latest".
- The same image (same tag) moves through dev → staging → production. We promote the artifact; we don't rebuild per environment.

### Environment promotion
1. Merge to `main` → CI builds, scans and pushes the image, then commits the tag to `values-dev.yaml` → Argo CD auto-syncs **dev**.
2. Promote to **staging**: run the `promote` workflow (target `staging`). It opens a PR that copies the tag from `values-dev.yaml` to `values-staging.yaml`. Merging the PR is the approval. Then click Sync on `nodes-api-staging`.
3. Promote to **production**: the same with target `production` (copies staging → production).

Git history is the deployment log: who promoted what, when, and who approved it.

### Deployment update strategy
`RollingUpdate` with `maxSurge: 1, maxUnavailable: 0`: Kubernetes starts one new pod, waits until its readiness probe passes, then removes one old pod. Capacity never drops below the replica count, and a broken image never becomes Ready, so the rollout stops and the old pods keep serving. On deletion, pods get SIGTERM and drain (graceful shutdown). In production the PDB keeps at least 2 pods during node drains. Topology spread puts replicas on different nodes.

_Tested vs described:_ the rollout settings are applied and the environments roll out cleanly, but I did not demonstrate a broken-image rollout stalling, the PDB during a drain, or graceful shutdown under load (see [docs/demo.md](docs/demo.md#not-tested)).

### Rollback
- **The normal way: `git revert` the tag-bump commit** (or the promotion PR). Argo CD syncs back to the previous tag; the old image is still in GHCR, because each commit gets its own tag and CI never overwrites an older one (GHCR itself doesn't prevent it). The rollback is reviewed and recorded like any other change.
- Emergency: Argo CD's History → Rollback in the UI. This is fast, but it disables auto-sync and Git no longer matches the cluster, so follow it with the revert.
- Plain `kubectl rollout undo` works but fights GitOps (selfHeal on dev reverts it).

_Not demonstrated in this run:_ the `git revert` rollback is the design; I did not perform one live.

## Security

| Layer | What is done |
|---|---|
| Image | Multi-stage build; static binary (`CGO_ENABLED=0`); final image `distroless/static:nonroot`: no shell, no package manager, UID 65532. Trivy blocks HIGH and CRITICAL vulnerabilities in CI; govulncheck blocks known vulnerabilities reachable from the code. |
| Identity and RBAC | A dedicated ServiceAccount per environment. One **ClusterRole with only `get`/`list` on `nodes`** (nodes are cluster-scoped, so a namespaced Role can't grant this), bound with a ClusterRoleBinding to that ServiceAccount only. Verified: it can list nodes, but can't delete nodes, list pods or read secrets ([demo](docs/demo.md#rbac)). |
| Pod | `runAsNonRoot`, fixed UID/GID, `readOnlyRootFilesystem`, `allowPrivilegeEscalation: false`, drop ALL capabilities, seccomp `RuntimeDefault`, CPU/memory requests and limits. |
| Namespace | Pod Security Admission `restricted` (enforce + warn + audit) on dev, staging and production. Verified: a root pod is rejected by the API server. |
| Network | NetworkPolicy: default-deny ingress for the namespace; the app accepts only TCP 8080; its egress is limited to DNS (kube-dns) and the API server. |
| Cluster | The API server listens on 127.0.0.1 only (not reachable from the network). |
| Supply chain | Actions pinned by SHA; least-privilege workflow tokens; unique per-commit SHA tags (not registry-enforced); the deployment source of truth is Git, reviewed through PRs. |

**Does kind enforce NetworkPolicy? Yes, and I tested it** ([demo](docs/demo.md#networkpolicy)). kind's default CNI (kindnet) has enforced NetworkPolicy since kind v0.24, through the bundled [kube-network-policies](https://github.com/kubernetes-sigs/kube-network-policies) controller (its log shows `Starting controller "kube-network-policies"`). With only the default-deny policy, a request to the app timed out. With the API-server egress rule removed, a fresh pod couldn't reach the API (`/nodes` → 502). One subtlety I hit: when I removed the egress rule from a *running* pod, `/nodes` kept working, because client-go reuses an already-open connection and policies are checked on new connections. Policy changes don't cut existing connections.

The API-server egress rule allows both the `kubernetes` Service IP (10.96.0.1:443) and the kind node network on port 6443 (172.18.0.0/16). Depending on the CNI, the check happens before or after the Service IP is translated to the real endpoint. On a real cluster you would narrow this to the control-plane endpoint.

## Observability

| Signal | What exists | Production |
|---|---|---|
| Health | `/health` drives liveness and readiness probes; Kubernetes restarts hung pods and removes unready ones from the Service. | Same, plus alerting on restarts and unavailable replicas. |
| Metrics | `/metrics`: request count by route/method/status code and a latency histogram (RED: rate, errors, duration), plus Go runtime metrics. Pods carry `prometheus.io/*` scrape annotations. Route labels are fixed strings, so cardinality is bounded. | Prometheus (kube-prometheus-stack) + Grafana; alerts on 5xx rate and p95 latency per environment. |
| Logs | Structured JSON to stdout, one line per request (method, path, status, duration_ms). Probe and scrape requests log at debug so they don't flood the logs. Log level per environment. | Loki (or a cloud log service) collecting stdout; query by namespace and pod. |
| Deployments | Argo CD shows sync and health status per environment and the history of revisions. | Argo CD notifications to the team chat on sync failures and degraded health. |

Alerts are code: the chart ships a ServiceMonitor and a PrometheusRule (off by default; `monitoring.enabled=true` with the Prometheus Operator). The rules fire on a /nodes 5xx ratio above 5%, p95 /nodes latency above 1 s, and no target up. Validated with `promtool check rules`.

No Prometheus or Grafana runs in this local setup, to stay within 16 GB. The app is ready to be scraped.

## Assumptions
- A local cluster is acceptable (the brief allows any cluster and says a live cluster isn't required at the interview).
- One cluster with three namespaces is enough to show environment separation for a demo.
- The repository is public, so Argo CD needs no Git credentials and the image can be pulled anonymously.
- Pushes to `main` by the pipeline's bot are allowed (no branch protection on this demo repo).

## Trade-offs
- **kind vs a cloud cluster:** $0, minutes to create, reproducible on any laptop; but no real HA, no cloud load balancer, no cloud identity. See ADR-002.
- **Namespaces vs separate clusters per environment:** cheap and simple here; but staging and production share one control plane, one blast radius, and the ClusterRole objects live side by side.
- **Helm vs Kustomize:** Helm gives one templated chart plus small values files per environment, and Argo CD renders it natively. The cost is templating syntax to read.
- **Manual sync for staging/production:** a human gate (PR merge + Sync) instead of fully automated delivery. Safer, slower.
- **Bot commits tag bumps straight to `main`:** simple; in a protected repo it should open a PR or use a GitHub App allowed to bypass.
- **Readiness = liveness = `/health`:** simple and avoids cascading restarts; a separate readiness check could also check the API.

## Known limitations
- Single laptop: all "nodes" are containers on one VM; one cluster for all environments.
- The `promote` workflow opens its PR with the built-in `GITHUB_TOKEN`, and GitHub doesn't run workflows for events caused by that token (it prevents recursive runs). On these PRs the `ci` run shows as failed with 0 jobs ("likely failed because of a workflow file issue"). To get real checks, I close and reopen the PR, which starts `ci` as me, and merge only after it passes ([demo](docs/demo.md#re-promotion)). In a real setup, the workflow would use a GitHub App token so CI runs by itself. (The first promotions, PRs #1 and #2, ran before "Allow GitHub Actions to create and approve pull requests" was turned on, so I opened those PRs by hand.)
- Argo CD uses the `default` AppProject (any repo, any namespace). Production should use an AppProject that limits the source repo, destination namespaces and allowed cluster-scoped kinds.
- Argo CD's admin password is the generated initial one; there is no SSO.
- No TLS or Ingress for the app; it is reached with `kubectl port-forward`.
- Terraform state is local (`terraform.tfstate`), not in a remote backend with locking.
- The image isn't signed and there is no SBOM.

## How this was built
I built this with Claude Code (an AI coding assistant) as a pair programmer: it wrote most of the code and configuration with me, step by step, and explained each step. The decisions are mine: the language, the cluster choice, accepting the defaults for the rest, the ADRs (in my own words) and the final review. I can explain and change any part of it.

## Production recommendations
- **Separate clusters per environment** (at least production separate from non-production), each with its own credentials and blast radius. Argo CD in a management cluster, or one per cluster.
- **Private AKS created by Terraform:** private API server (no public endpoint), nodes in a private VNet, access through a bastion/VPN or Azure's private link, Azure AD (Entra ID) for kubectl access, Azure CNI with network policy (Cilium or Calico), remote Terraform state in a storage account with locking.
- **Observability stack:** Prometheus + Grafana (kube-prometheus-stack), Loki for logs, alerting on SLOs (error rate, latency), Argo CD notifications.
- **Secrets:** External Secrets Operator syncing from Azure Key Vault; no secrets in Git.
- **Supply chain:** sign images with **cosign** in CI and verify the signature at admission (Kyverno or the Sigstore policy controller); generate an SBOM.
- **Deploy by digest:** tags in GHCR can be overwritten, so CI should record the pushed image's digest (`@sha256:…`) in the values file and production should run that digest, not the tag.
- **Policy:** an Argo CD AppProject per team, branch protection with required reviews and status checks, CODEOWNERS on `values-production.yaml`.
- **Delivery:** a GitHub App for the pipeline's commits and PRs; progressive delivery (canary) for production once there is real traffic.
