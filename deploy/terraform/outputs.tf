output "cluster_id" {
  description = "The ID of the Kubernetes cluster"
  value       = digitalocean_kubernetes_cluster.k8s_cluster.id
}

output "postgres_private_uri" {
  description = "Private connection string for PostgreSQL"
  value       = digitalocean_database_cluster.postgres.private_uri
  sensitive   = true
}

output "cluster_node_subnet" {
  description = "Cluster VPC ID"
  value       = digitalocean_vpc.sustoj_vpc.id
}

