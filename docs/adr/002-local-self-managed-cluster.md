# ADR-002: A local, self-managed cluster (kind), created with Terraform

- Status: accepted
- Date: 2026-11-26

## Context
The brief lets me pick any kind of Kubernetes cluster (managed or self-managed, cloud or on-premises), but I must create it myself as part of the solution. Options: a managed cloud cluster (for example AKS on the Azure free credit), or a local self-managed cluster on my laptop.

"Self-managed" means you run the control plane yourself (kind, kubeadm, k3s, RKE2), as opposed to managed (AKS, EKS, GKE). kind is self-managed and local, built for dev and test.

## Decision
I chose local over cloud because it's much faster to set up, which matters for me in the time I have. It also makes running the solution on other people's machines, and reproducing it, much easier and better.

Concretely: kind (1 control-plane + 2 workers) created by Terraform with the community kind provider, and Argo CD installed with Terraform's Helm provider.

## Consequences
- Nodes are containers on one Mac: no real high availability.
- No cloud load balancer and no cloud identity (workload identity).
- The private-API bonus is weak locally: the API server listens on the Mac's loopback (127.0.0.1) only, so it isn't exposed to any network, but this isn't the same as a private cloud cluster.
- Production recommendation: a private AKS cluster created by Terraform (see README).

## Fixes to remember
- Add portability: nothing here is cloud-specific; the same repo runs on AKS, EKS or OpenShift.
- Say "fast feedback loop", not only "faster for me".
