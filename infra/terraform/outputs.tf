output "cluster_name" {
  value = kind_cluster.this.name
}

output "api_endpoint" {
  description = "Kubernetes API endpoint (loopback only)."
  value       = kind_cluster.this.endpoint
}

output "argocd_admin_password_cmd" {
  description = "Command that prints the initial Argo CD admin password."
  value       = "kubectl -n argocd get secret argocd-initial-admin-secret -o jsonpath='{.data.password}' | base64 -d"
}
