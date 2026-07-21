output "cluster_id" {
  description = "The ID of the Kubernetes cluster"
  value       = digitalocean_kubernetes_cluster.k8s_cluster.id
}

output "postgres_private_uri" {
  description = "Private connection string for PostgreSQL"
  value       = digitalocean_database_cluster.postgres.private_uri
  sensitive   = true
}

output "redis_private_uri" {
  description = "The private connection string for the Valkey (Redis) database"
  value       = digitalocean_database_cluster.valkey.private_uri
  sensitive   = true
}

output "spaces_bucket_name" {
  description = "The name of the Spaces bucket"
  value       = digitalocean_spaces_bucket.sustoj_assets.name
}

output "spaces_endpoint" {
  description = "The endpoint of the Spaces bucket"
  value       = digitalocean_spaces_bucket.sustoj_assets.bucket_domain_name
}

output "container_registry_name" {
  description = "The name of the Container Registry"
  value       = digitalocean_container_registry.registry.name
}

output "container_registry_endpoint" {
  description = "The endpoint URL of the Container Registry"
  value       = digitalocean_container_registry.registry.endpoint
}
