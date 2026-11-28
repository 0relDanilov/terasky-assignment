# Demo: real outputs from the local run (2026-11-28)

These are the outputs of my run on the laptop (kind on Colima), trimmed and annotated, not copied verbatim: long commands are shortened, some outputs are summarised, and the `HTTP <code> in <time>` lines come from `curl -w` flags that the shortened commands don't show. Images were pulled from GHCR, built and pushed by CI, and Argo CD synced all three environments from this GitHub repo. Most sections were captured at image `2349694`. The [last section](#re-promotion) shows all three environments re-promoted to `d5ca14e`, after the grading fixes (base images pinned by digest, `golang.org/x/net` updated).

Contents: [Nodes](#nodes) · [Argo CD syncing from GitHub](#argo-cd) · [/health and /nodes per environment](#http) · [RBAC](#rbac) · [Pod Security](#pod-security) · [NetworkPolicy](#networkpolicy) · [CI and promotion](#ci-and-promotion) · [Re-promotion to d5ca14e](#re-promotion) · [What was not tested](#not-tested)

## Nodes
```
$ kubectl get nodes -o wide
NAME                    STATUS   ROLES           AGE   VERSION   INTERNAL-IP   EXTERNAL-IP   OS-IMAGE                       KERNEL-VERSION              CONTAINER-RUNTIME
terasky-control-plane   Ready    control-plane   40m   v1.37.0   172.18.0.2    <none>        Debian GNU/Linux 13 (trixie)   6.8.0-117-generic (amd64)   containerd://2.3.4
terasky-worker          Ready    <none>          40m   v1.37.0   172.18.0.3    <none>        Debian GNU/Linux 13 (trixie)   6.8.0-117-generic (amd64)   containerd://2.3.4
terasky-worker2         Ready    <none>          40m   v1.37.0   172.18.0.4    <none>        Debian GNU/Linux 13 (trixie)   6.8.0-117-generic (amd64)   containerd://2.3.4
```

<a id="argo-cd"></a>
## Argo CD syncing from GitHub
dev synced automatically after CI committed the tag bump (`deploy(dev): nodes-api 2349694`). staging and production were synced manually after their promotion PRs were merged. All three run the same image, at the same Git revision.
```
$ kubectl -n argocd get applications -o custom-columns='NAME:.metadata.name,SYNC:.status.sync.status,HEALTH:.status.health.status,REVISION:.status.sync.revision,REPO:.spec.source.repoURL'
NAME                   SYNC     HEALTH    REVISION                                   REPO
nodes-api-dev          Synced   Healthy   58ae9c413b24a599e6ffb65c381bcf2519be1c29   https://github.com/0relDanilov/terasky-assignment.git
nodes-api-production   Synced   Healthy   58ae9c413b24a599e6ffb65c381bcf2519be1c29   https://github.com/0relDanilov/terasky-assignment.git
nodes-api-staging      Synced   Healthy   58ae9c413b24a599e6ffb65c381bcf2519be1c29   https://github.com/0relDanilov/terasky-assignment.git
$ kubectl get pods -A -l app.kubernetes.io/name=nodes-api -o custom-columns='NAMESPACE:.metadata.namespace,POD:.metadata.name,NODE:.spec.nodeName,IMAGE:.spec.containers[0].image'
NAMESPACE    POD                          NODE              IMAGE
dev          nodes-api-57d9457996-944pq   terasky-worker2   ghcr.io/0reldanilov/nodes-api:2349694
production   nodes-api-57df6bfd96-8wbhd   terasky-worker2   ghcr.io/0reldanilov/nodes-api:2349694
production   nodes-api-57df6bfd96-hwl5x   terasky-worker2   ghcr.io/0reldanilov/nodes-api:2349694
production   nodes-api-57df6bfd96-tzcnm   terasky-worker    ghcr.io/0reldanilov/nodes-api:2349694
staging      nodes-api-659ff55d9f-qwmch   terasky-worker    ghcr.io/0reldanilov/nodes-api:2349694
staging      nodes-api-659ff55d9f-wttlv   terasky-worker2   ghcr.io/0reldanilov/nodes-api:2349694
```

<a id="http"></a>
## /health and /nodes in each environment
Reached with `kubectl port-forward` to each environment's Service.
```
### dev (kubectl -n dev port-forward svc/nodes-api 18081:80)
$ curl -s localhost:18081/health
{"status":"ok"}

$ curl -s localhost:18081/nodes | python3 -m json.tool
{
    "currentNode": "terasky-worker2",
    "count": 3,
    "nodes": [
        {
            "name": "terasky-control-plane",
            "roles": [
                "control-plane"
            ],
            "ready": true,
            "kubeletVersion": "v1.37.0",
            "internalIP": "172.18.0.2",
            "current": false
        },
        {
            "name": "terasky-worker",
            "roles": [],
            "ready": true,
            "kubeletVersion": "v1.37.0",
            "internalIP": "172.18.0.3",
            "current": false
        },
        {
            "name": "terasky-worker2",
            "roles": [],
            "ready": true,
            "kubeletVersion": "v1.37.0",
            "internalIP": "172.18.0.4",
            "current": true
        }
    ]
}

### staging (kubectl -n staging port-forward svc/nodes-api 18082:80)
$ curl -s localhost:18082/health
{"status":"ok"}

$ curl -s localhost:18082/nodes | python3 -m json.tool
{
    "currentNode": "terasky-worker2",
    "count": 3,
    "nodes": [
        {
            "name": "terasky-control-plane",
            "roles": [
                "control-plane"
            ],
            "ready": true,
            "kubeletVersion": "v1.37.0",
            "internalIP": "172.18.0.2",
            "current": false
        },
        {
            "name": "terasky-worker",
            "roles": [],
            "ready": true,
            "kubeletVersion": "v1.37.0",
            "internalIP": "172.18.0.3",
            "current": false
        },
        {
            "name": "terasky-worker2",
            "roles": [],
            "ready": true,
            "kubeletVersion": "v1.37.0",
            "internalIP": "172.18.0.4",
            "current": true
        }
    ]
}

### production (kubectl -n production port-forward svc/nodes-api 18083:80)
$ curl -s localhost:18083/health
{"status":"ok"}

$ curl -s localhost:18083/nodes | python3 -m json.tool
{
    "currentNode": "terasky-worker2",
    "count": 3,
    "nodes": [
        {
            "name": "terasky-control-plane",
            "roles": [
                "control-plane"
            ],
            "ready": true,
            "kubeletVersion": "v1.37.0",
            "internalIP": "172.18.0.2",
            "current": false
        },
        {
            "name": "terasky-worker",
            "roles": [],
            "ready": true,
            "kubeletVersion": "v1.37.0",
            "internalIP": "172.18.0.3",
            "current": false
        },
        {
            "name": "terasky-worker2",
            "roles": [],
            "ready": true,
            "kubeletVersion": "v1.37.0",
            "internalIP": "172.18.0.4",
            "current": true
        }
    ]
}

$ curl -s localhost:18083/metrics | grep -E '^http_requests_total'
http_requests_total{code="200",method="GET",route="/health"} 9
http_requests_total{code="200",method="GET",route="/nodes"} 1

```

All three port-forwards landed on a pod on `terasky-worker2`. Asking a production pod on the *other* worker directly shows that `current` follows the pod:
```
$ kubectl -n production port-forward pod/nodes-api-57df6bfd96-tzcnm 18090:8080
$ curl -s localhost:18090/nodes   (summarised)
currentNode: terasky-worker
  terasky-control-plane current= False
  terasky-worker current= True
  terasky-worker2 current= False
```

## RBAC
The app's ServiceAccount can read nodes and nothing else; the namespace's `default` ServiceAccount can't even do that.
```
$ kubectl auth can-i get nodes --as=system:serviceaccount:production:nodes-api 2>/dev/null
yes
$ kubectl auth can-i list nodes --as=system:serviceaccount:production:nodes-api 2>/dev/null
yes
$ kubectl auth can-i delete nodes --as=system:serviceaccount:production:nodes-api 2>/dev/null
no
$ kubectl auth can-i list pods -n production --as=system:serviceaccount:production:nodes-api 2>/dev/null
no
$ kubectl auth can-i get secrets -n production --as=system:serviceaccount:production:nodes-api 2>/dev/null
no
$ kubectl auth can-i list nodes --as=system:serviceaccount:production:default 2>/dev/null
no
$ kubectl get clusterrole nodes-api-production-node-reader -o jsonpath='{.rules}'
[{"apiGroups":[""],"resources":["nodes"],"verbs":["get","list"]}]

```

## Pod Security
```
$ kubectl get ns dev staging production -L pod-security.kubernetes.io/enforce
NAME         STATUS   AGE     ENFORCE
dev          Active   3m33s   restricted
staging      Active   3m33s   restricted
production   Active   3m33s   restricted
$ kubectl -n production run rootpod --image=busybox --restart=Never -- sleep 60
Error from server (Forbidden): pods "rootpod" is forbidden: violates PodSecurity "restricted:latest": allowPrivilegeEscalation != false (container "rootpod" must set securityContext.allowPrivilegeEscalation=false), unrestricted capabilities (container "rootpod" must set securityContext.capabilities.drop=["ALL"]), runAsNonRoot != true (pod or container "rootpod" must set securityContext.runAsNonRoot=true), seccompProfile (pod or container "rootpod" must set securityContext.seccompProfile.type to "RuntimeDefault" or "Localhost")
```

## NetworkPolicy
Run in a throwaway namespace `np-demo` (labelled `restricted`, chart installed with `helm install ... -f values-dev.yaml`), with a curl pod in `default` as the client. Deleted afterwards.

**1. Baseline (both policies from the chart): works**
```
$ kubectl -n np-demo get networkpolicy
NAME                   POD-SELECTOR                                                            AGE
default-deny-ingress   <none>                                                                  3s
nodes-api              app.kubernetes.io/instance=nodes-api,app.kubernetes.io/name=nodes-api   3s
$ kubectl exec -n default curl -- curl -s http://nodes-api.np-demo/health
{"status":"ok"}  HTTP 200
$ kubectl exec -n default curl -- curl -s -o /dev/null http://nodes-api.np-demo/nodes
  HTTP 200 in 0.016736s
```

**2. Remove the API-server egress rules on the running pod (DNS only): still works**, because client-go reuses its already-open connection, and policies are checked on new connections.
```
$ kubectl -n np-demo patch networkpolicy nodes-api --type=json -p='[{"op":"replace","path":"/spec/egress","value":[ ...kube-dns port 53 only... ]}]'
networkpolicy.networking.k8s.io/nodes-api patched
$ kubectl exec -n default curl -- curl -s -o /dev/null http://nodes-api.np-demo/nodes
  HTTP 200 in 0.007673s
```

**3. Restart the pod: new connections to the API are blocked → 502** (egress is enforced)
```
$ kubectl -n np-demo rollout restart deploy/nodes-api && kubectl -n np-demo rollout status deploy/nodes-api
$ kubectl exec -n default curl -- curl -s http://nodes-api.np-demo/health
{"status":"ok"}  HTTP 200 in 0.003789s
$ kubectl exec -n default curl -- curl -s http://nodes-api.np-demo/nodes
{"error":"cannot list nodes from the Kubernetes API"}  HTTP 502
(client timing dropped: curl reported 4.95 s, which can't be right next to the server's 5001 ms for the same request, so I don't rely on it)
$ kubectl -n np-demo logs deploy/nodes-api | grep -E 'listing nodes failed|"path":"/nodes"'
{"time":"2026-11-28T15:19:53.635735372Z","level":"ERROR","msg":"listing nodes failed","error":"Get \"https://10.96.0.1:443/api/v1/nodes\": context deadline exceeded"}
{"time":"2026-11-28T15:19:53.635880845Z","level":"INFO","msg":"request","method":"GET","path":"/nodes","status":502,"duration_ms":5001}
```
Note: in my first attempt, a request sent the moment the rollout finished timed out (no response at all) instead of returning 502. Waiting about 8 seconds after the restart gave the consistent result above. I didn't dig into why (probably the policy engine programming the new pod's rules).

**4. Delete the app's allow policy, leaving only `default-deny-ingress`: blocked** (ingress is enforced)
```
$ kubectl -n np-demo delete networkpolicy nodes-api
networkpolicy.networking.k8s.io "nodes-api" deleted from np-demo namespace
$ kubectl exec -n default curl -- curl -s -m 8 http://nodes-api.np-demo/health
  HTTP 000
command terminated with exit code 28      (28 = curl timeout)
```

## CI and promotion
- First pipeline run on `main` (run [46158289221](https://github.com/0relDanilov/terasky-assignment/actions/runs/46158289221)): `test` → `image` (build, Trivy CRITICAL gate, push `ghcr.io/0reldanilov/nodes-api:2349694`) → `deploy-dev` (commit `058d74a deploy(dev): nodes-api 2349694`). All green.
- Promotion: the `promote` workflow ran for staging and for production. Each time it pushed the branch and the commit (`promote/<env>-2349694`), then failed at `gh pr create` with `GitHub Actions is not permitted to create or approve pull requests`, because that repository setting was off at the time. I opened the PRs from those branches by hand: [#1 staging](https://github.com/0relDanilov/terasky-assignment/pull/1) and [#2 production](https://github.com/0relDanilov/terasky-assignment/pull/2) (per the Actions tab: CI on #2 finished at 15:16:56Z and the PR was merged at 15:17:25Z, so it passed before the merge; #1 was merged at 15:15:39Z, one second after its CI run started, so it was merged **before** CI finished. That run passed at 15:16:42Z). Then I synced both in Argo CD.

<a id="re-promotion"></a>
## Re-promotion to d5ca14e (after the grading fixes)
After the fixes, CI on `main` built `d5ca14e` (base images pinned by digest, `x/net` v0.63.0) and passed the new gates (govulncheck, Trivy HIGH/CRITICAL), and the bot bumped dev. With "Allow GitHub Actions to create and approve pull requests" turned on, the `promote` workflow opened both PRs itself: [#3 staging](https://github.com/0relDanilov/terasky-assignment/pull/3) and [#4 production](https://github.com/0relDanilov/terasky-assignment/pull/4), each authored by `app/github-actions`.

CI on those PRs, from the Actions tab:
- When the bot opened each PR, GitHub recorded a `ci` run with **0 jobs and conclusion failure** ("This run likely failed because of a workflow file issue"): runs 46186365759 (#3) and 46186596504 (#4). The workflow file wasn't the problem; the same file on the same commit passed minutes later. As far as I can tell, this is GitHub not running workflows for events caused by the built-in `GITHUB_TOKEN`.
- I closed and reopened each PR, which starts `ci` as me. Run 46186410461 (#3) passed at 20:27:25Z, and the PR was merged at 20:27:44Z. Run 46186607034 (#4) passed at 20:29:41Z, and the PR was merged at 20:30:07Z. Both were merged **after** CI passed.
- Then I synced staging and production in Argo CD.

```
$ kubectl -n argocd get applications
NAME                   SYNC     HEALTH    REVISION
nodes-api-dev          Synced   Healthy   c2191a8b2571850ae4570b3231ec5ea68d83c1a5
nodes-api-production   Synced   Healthy   c2191a8b2571850ae4570b3231ec5ea68d83c1a5
nodes-api-staging      Synced   Healthy   c2191a8b2571850ae4570b3231ec5ea68d83c1a5

$ kubectl get pods -A -l app.kubernetes.io/name=nodes-api   (columns: namespace, pod, node, image)
NAMESPACE    POD                          NODE              IMAGE
dev          nodes-api-6559bfddf6-m6ll7   terasky-worker2   ghcr.io/0reldanilov/nodes-api:d5ca14e
production   nodes-api-6cdf5945b4-5tgl6   terasky-worker2   ghcr.io/0reldanilov/nodes-api:d5ca14e
production   nodes-api-6cdf5945b4-kmrcm   terasky-worker    ghcr.io/0reldanilov/nodes-api:d5ca14e
production   nodes-api-6cdf5945b4-qcwr7   terasky-worker    ghcr.io/0reldanilov/nodes-api:d5ca14e
staging      nodes-api-68978fbc5-lv62l    terasky-worker    ghcr.io/0reldanilov/nodes-api:d5ca14e
staging      nodes-api-68978fbc5-wclxq    terasky-worker    ghcr.io/0reldanilov/nodes-api:d5ca14e

# per environment, via kubectl port-forward svc/nodes-api (the /nodes output is summarised)
dev:        /health {"status":"ok"}   /nodes currentNode=terasky-worker2 count=3 current=['terasky-worker2']
staging:    /health {"status":"ok"}   /nodes currentNode=terasky-worker  count=3 current=['terasky-worker']
production: /health {"status":"ok"}   /nodes currentNode=terasky-worker  count=3 current=['terasky-worker']
```
Both staging pods ended up on `terasky-worker`. The topology spread is `ScheduleAnyway` (a preference, not a rule), so this is allowed.

<a id="not-tested"></a>
## What was not tested in this run
These are described in the README and rely on standard Kubernetes or Argo CD behaviour, but I did not demonstrate them here:
- A rollout of a broken image stalling (readiness never passes, old pods keep serving).
- Rollback by `git revert` of a tag bump.
- The production PodDisruptionBudget during a `kubectl drain`.
- Graceful shutdown draining in-flight requests on SIGTERM (it is covered by the code, not by a test).
- Argo CD `selfHeal` reverting a manual change in dev.
