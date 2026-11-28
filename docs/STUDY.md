# Study notes (for the 2026-12-02 review)

Read this once top to bottom, then try to answer the 15 questions out loud without looking.

## The whole thing in 30 seconds
A Go service lists the cluster's nodes. Terraform creates a kind cluster and installs Argo CD. One Helm chart with three values files becomes three environments (namespaces), each an Argo CD Application. CI builds an image tagged with the Git SHA, scans it, pushes it, and writes the tag into `values-dev.yaml`. Argo CD makes the cluster match Git. Promotion is a PR that copies the tag up one environment. Rollback is `git revert`.

## Components: what, why, what to say

### The app (`app/`)
- **What:** an HTTP server with `/health`, `/nodes` and `/metrics`. `/nodes` calls the Kubernetes API (`client.CoreV1().Nodes().List`) and maps each node to name, roles, Ready, kubelet version and internal IP. `current` is true where `node.Name == NODE_NAME`.
- **Roles** come from labels: `node-role.kubernetes.io/control-plane` → `control-plane`. Workers in kind have no role label, so their roles list is empty.
- **NODE_NAME** comes from the **Downward API**: the Deployment sets an env var from `fieldRef: spec.nodeName`. The scheduler picked the node; the kubelet fills it in when it starts the pod.
- **Auth:** `rest.InClusterConfig()` reads the token at `/var/run/secrets/kubernetes.io/serviceaccount/token` and the API address from the `KUBERNETES_SERVICE_HOST` env vars. Kubernetes mounts the token because the pod uses a ServiceAccount.
- **Graceful shutdown:** `signal.NotifyContext` waits for SIGTERM, then `srv.Shutdown` stops accepting new connections and waits (up to 10 s) for in-flight requests. Kubernetes sends SIGTERM, waits `terminationGracePeriodSeconds` (30), then SIGKILL.
- **Logs:** `log/slog` with a JSON handler, one line per request. `/health` and `/metrics` log at debug so probes don't flood the logs.
- **Metrics:** a counter `http_requests_total{route,method,code}` and a histogram `http_request_duration_seconds{route,method}`. The route label is a fixed string such as `/nodes`, never the raw URL, so the number of time series stays bounded (cardinality).
- **Tests:** `k8s.io/client-go/kubernetes/fake` is an in-memory clientset; the tests create 3 fake nodes and check `current`, roles, Ready and the 405 response for POST.
- **Why Go:** ADR-001 (extensibility via client-go, a single binary means a small image, smaller attack surface).

### Dockerfile (`app/Dockerfile`)
- **Multi-stage:** stage 1 `golang:1.27` compiles; stage 2 copies only the binary. Build tools never reach production.
- **`CGO_ENABLED=0`:** a fully static binary with no dependency on libc, so it runs on an image with no OS libraries.
- **`distroless/static:nonroot`:** CA certificates, tzdata and `/etc/passwd`; no shell, no package manager; runs as UID 65532. Nobody can `kubectl exec` into a shell, and an attacker has no tools.
- **What a scanner still finds:** CVEs in the Go standard library version and in Go modules (client-go, etc.). Trivy reads the module list embedded in the binary.
- `go.mod`/`go.sum` are copied before the code, so the dependency download layer stays cached.

### Terraform (`infra/terraform/`)
- **`tehcyx/kind` provider:** the `kind_cluster` resource creates the cluster (1 control-plane + 2 workers) and writes `~/.kube/config`. It outputs the endpoint and certificates.
- **`hashicorp/helm` provider:** `helm_release.argocd` installs the argo-cd chart, using the cluster credentials from the kind resource. Dex, notifications and ApplicationSet are off to save RAM.
- **Why Terraform:** the brief says to create the cluster yourself. IaC makes that repeatable (`apply` / `destroy`), and the same tool would create AKS in production.
- **State:** local `terraform.tfstate` (gitignored). In a team: a remote backend with locking (an Azure Storage account, S3 + DynamoDB).
- Node image pinned by **digest** so every run gets exactly the same Kubernetes build.

### Colima
- Docker Desktop doesn't support macOS Ventura anymore. Colima runs a small Linux VM (Apple Virtualization.framework) with the Docker engine; the `docker` CLI talks to it through a socket. kind needs Docker because each kind "node" is a container.

### Helm chart (`charts/nodes-api/`)
- **One chart, three values files.** `values.yaml` holds the defaults; `values-<env>.yaml` overrides tag, replicas, resources, log level and the PDB.
- **ServiceAccount:** the app's own identity instead of the namespace's `default` one.
- **ClusterRole + ClusterRoleBinding:** nodes are cluster-scoped, so a namespaced Role can't grant access to them. Only `get` and `list`, only `nodes`. The name includes the namespace (`nodes-api-production-node-reader`) because ClusterRoles are cluster-wide and each environment installs its own.
- **Deployment:** RollingUpdate `maxSurge 1 / maxUnavailable 0`; liveness + readiness on `/health`; the pod and container securityContext; requests and limits; topology spread across nodes; the Downward API env var.
- **Service:** ClusterIP, port 80 → container port 8080.
- **PDB (production only):** `minAvailable: 2` of 3. A node drain can evict only one pod at a time.
- **NetworkPolicies:** `default-deny-ingress` (every pod in the namespace) + `nodes-api` (ingress only on 8080; egress only to kube-dns on 53 and the API server).
- **Why Helm over Kustomize:** one template with typed values per environment; `helm lint` in CI; Argo CD renders Helm natively. Kustomize would work too (base + overlays); I chose Helm because the environments differ only in values.

### Liveness vs readiness
- **Liveness fails** → the kubelet restarts the container (for when it's stuck).
- **Readiness fails** → the pod is removed from the Service endpoints, with no restart (for when it can't serve right now). Readiness is also what makes rolling updates safe.
- Neither checks the Kubernetes API: if the API is down, restarting all the pods would make things worse (a cascading failure).

### Namespaces + Pod Security Admission (`gitops/namespaces.yaml`)
- PSA is built into the API server (it replaced PodSecurityPolicy, which was removed in 1.25). The label `pod-security.kubernetes.io/enforce: restricted` makes the API server reject non-compliant pods. `warn` and `audit` report them.
- `restricted` requires: runAsNonRoot, no privilege escalation, drop ALL capabilities, a seccomp profile, and no hostPath/hostNetwork.

### Argo CD (`gitops/apps/`)
- **What:** a GitOps controller. It pulls the repo, renders the chart with the env's values file, compares the result with the cluster, and syncs. It works by pull: CI never needs cluster credentials.
- **dev:** `automated` with `prune` (delete what was removed from Git) and `selfHeal` (undo manual kubectl changes).
- **staging/production:** no `automated`; the app shows OutOfSync after the PR merges, and a human clicks Sync.
- **Finalizer** `resources-finalizer.argocd.argoproj.io`: deleting the Application also deletes its resources.

### CI (`.github/workflows/ci.yaml`)
- **PR:** vet, test (with `-race`), helm lint per env, build, Trivy (CRITICAL, fixed only → fail).
- **main:** the same, plus push to GHCR with tag = short SHA, then commit the tag to `values-dev.yaml`.
- **Why scan before push:** a vulnerable image never reaches the registry.
- **Pinned actions:** `uses: actions/checkout@<sha>`. A tag can be moved to malicious code (this happened to trivy-action in 2026); a SHA can't.
- **Token permissions:** read-only by default; `packages: write` only in the image job, `contents: write` only in the bump job.
- **No loop:** a commit pushed with `GITHUB_TOKEN` doesn't trigger new workflow runs, and the `paths:` filter only builds on `app/**` changes.

### Promotion (`.github/workflows/promote.yaml`)
- A manual workflow with a dropdown: `staging` or `production`. It reads the tag from the lower env's values file, writes it into the target's, and opens a PR. Merging the PR is the approval.

### NetworkPolicy on kind
- kindnet has enforced NetworkPolicy since kind v0.24 (kube-network-policies). Tested: default-deny blocked ingress; removing the API egress rule made `/nodes` fail in a fresh pod.
- Gotcha: policies are checked on **new** connections. A running pod kept its open connection to the API after I removed the rule.

## The 15 likely questions, with short answers

1. **Walk me through what happens from a commit to production.**
   PR → CI checks (vet, test, lint, build, Trivy). Merge → CI builds `nodes-api:<sha>`, scans, pushes to GHCR, commits the tag to `values-dev.yaml` → Argo CD auto-syncs dev. `promote` workflow → PR dev→staging → merge → Sync staging. The same for production. The image is built once and promoted.

2. **Why a ClusterRole and not a Role? Isn't that more privilege?**
   Nodes are cluster-scoped; a Role only grants namespaced resources, so it can't grant nodes. "Cluster" here is about scope, not power: the ClusterRole has only get/list on nodes, nothing else. Checked with `kubectl auth can-i`: it can't list pods, read secrets or delete nodes.

3. **How does the pod know which node it's on?**
   The Downward API: `env NODE_NAME` from `fieldRef: spec.nodeName`. The app compares each node's name with it. It doesn't need extra RBAC, since it doesn't read its own Pod object.

4. **How does the app authenticate to the API server?**
   With the ServiceAccount token that Kubernetes mounts into the pod (a short-lived projected token, rotated by the kubelet). `rest.InClusterConfig()` reads it along with the CA cert. RBAC then authorizes `system:serviceaccount:<ns>:nodes-api`.

5. **Why tag with the Git SHA and not `latest` or semver?**
   A SHA is immutable and traceable to the exact commit. `latest` moves: you can't tell what's running, `IfNotPresent` caches stale images, and you can't roll back. Semver is good for released libraries or products; for a continuously deployed service the SHA is simpler. You could add both.

6. **How do you roll back?**
   `git revert` the tag-bump or promotion commit, and Argo CD syncs to the previous tag, whose image still exists. For an emergency, Argo CD's UI rollback is faster, but then Git no longer matches the cluster, so follow it with a revert.

7. **What happens if the new version is broken during a rollout?**
   `maxUnavailable: 0`: old pods stay until a new pod is Ready. A broken pod fails readiness, so the rollout stalls, the old pods keep serving, and Argo CD shows Degraded/Progressing. You fix it by rolling back in Git. `progressDeadlineSeconds` (600 s by default) marks the Deployment as failed.

8. **Why is staging/production manual sync? Isn't that anti-GitOps?**
   GitOps means Git is the source of truth, not necessarily auto-sync. The approval is the PR merge; manual sync adds a deliberate moment to deploy (a change window, watching dashboards). With good tests and canaries, I'd turn on auto-sync for staging first.

9. **Why one cluster with namespaces? What would you do in production?**
   For a laptop demo, it's cheap and shows the structure. In production: separate clusters (at least prod vs non-prod) for blast radius, upgrades and access control. The chart and values stay the same; only the Argo CD destination changes.

10. **Does your NetworkPolicy actually do anything on kind?**
    Yes, tested: kindnet ≥ v0.24 enforces it. Default-deny blocked ingress; without the egress rule, `/nodes` timed out to `10.96.0.1:443` and returned 502. Policies apply to new connections; existing ones survived a policy change.

11. **What does your security look like at each layer?**
    Image (distroless, nonroot, static, Trivy) → pod (nonroot, read-only FS, no privilege escalation, no capabilities, seccomp) → namespace (PSA restricted) → RBAC (least privilege) → network (default-deny, narrow egress) → cluster (API on loopback) → pipeline (pinned actions, minimal token permissions, PR reviews).

12. **How would you monitor this in production? What would you alert on?**
    Prometheus scrapes `/metrics`; Grafana dashboards show RED per env (request rate, error rate from `code=~"5.."`, p95 latency from the histogram). Alerts: 5xx ratio above a threshold, p95 latency, pod restarts, unavailable replicas, Argo CD app Degraded. Logs: JSON → Loki, filtered by namespace and pod.

13. **Why does `/health` not check the Kubernetes API?**
    The liveness probe would restart every pod whenever the API is slow, which doesn't fix the API and takes the service down entirely. Health should mean "this process works"; dependency failures show up as 502s and in metrics.

14. **How would you make the cluster API private in the cloud?**
    A private AKS cluster from Terraform: the API server has only a private IP in the VNet (Private Link), there is no public endpoint, and access goes through a jump host, VPN or a self-hosted CI runner inside the VNet. Entra ID for kubectl auth. Argo CD runs inside, so it pulls from Git and needs no inbound access. Locally, the equivalent is the API listening on 127.0.0.1.

15. **What would you improve with more time?**
    An AppProject restricting Argo CD; cosign signing + admission verification; an SBOM; a GitHub App token so promotion PRs run CI; branch protection + CODEOWNERS on production values; Prometheus/Grafana/Loki actually running; remote Terraform state; separate clusters per env; External Secrets if the app ever needs secrets.

## Things to be able to do live
- `kubectl get nodes`, `kubectl -n production get pods -o wide` (pods spread across workers).
- Port-forward and curl `/nodes`; point at `"current": true` and match it to `-o wide`.
- `kubectl auth can-i list nodes --as=system:serviceaccount:production:nodes-api` → yes; `... list pods` → no.
- Change `replicas` in `values-dev.yaml`, push, and watch Argo CD sync dev.
- Explain any line of `deployment.yaml` and `ci.yaml`.
