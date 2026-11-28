variable "cluster_name" {
  description = "Name of the kind cluster."
  type        = string
  default     = "terasky"
}

variable "node_image" {
  description = "kindest/node image, pinned by digest so every run gets the same Kubernetes build."
  type        = string
  default     = "kindest/node:v1.37.0@sha256:a1ed56cfb0e7b93589bdf97c8cd566405a265939e3620fc4f5de89adff580ae5"
}

variable "argocd_chart_version" {
  description = "Version of the argo-cd Helm chart (argoproj/argo-helm)."
  type        = string
  default     = "10.20.0"
}
