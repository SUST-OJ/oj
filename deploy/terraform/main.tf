# VPC to isolate our resources
resource "digitalocean_vpc" "sustoj_vpc" {
  name     = "sustoj-vpc"
  region   = var.region
  ip_range = "10.10.10.0/24"
}

data "digitalocean_kubernetes_versions" "latest" {
  # Removing version_prefix to ensure we always get a valid latest version for the region
}

# Managed Kubernetes Cluster
resource "digitalocean_kubernetes_cluster" "k8s_cluster" {
  name     = var.cluster_name
  region   = var.region
  version  = data.digitalocean_kubernetes_versions.latest.latest_version
  vpc_uuid = digitalocean_vpc.sustoj_vpc.id

  node_pool {
    name       = "worker-pool"
    size       = var.node_size
    node_count = var.node_count
  }
}

# Managed PostgreSQL Database
resource "digitalocean_database_cluster" "postgres" {
  name                 = "sustoj-pg"
  engine               = "pg"
  version              = "16"
  size                 = var.db_size
  region               = var.region
  node_count           = 1
  private_network_uuid = digitalocean_vpc.sustoj_vpc.id
}

# Dedicated database and user for SUST-OJ
resource "digitalocean_database_db" "sustoj_db" {
  cluster_id = digitalocean_database_cluster.postgres.id
  name       = "sustoj"
}

resource "digitalocean_database_user" "sustoj_user" {
  cluster_id = digitalocean_database_cluster.postgres.id
  name       = "sustoj"

  settings {}
}

# Managed Valkey Database (Redis Replacement)
resource "digitalocean_database_cluster" "valkey" {
  name                 = "sustoj-valkey"
  engine               = "valkey"
  version              = 8
  size                 = var.redis_size
  region               = var.region
  node_count           = 1
  private_network_uuid = digitalocean_vpc.sustoj_vpc.id
}



# Spaces Bucket (S3 Compatible) for Assets
resource "digitalocean_spaces_bucket" "sustoj_assets" {
  name   = "sustoj-assets-${random_id.bucket_suffix.hex}"
  region = var.region
}

resource "random_id" "bucket_suffix" {
  byte_length = 4
}

# Container Registry
resource "digitalocean_container_registry" "registry" {
  name                   = "sustoj-registry-${random_id.registry_suffix.hex}"
  subscription_tier_slug = "basic"
}

resource "random_id" "registry_suffix" {
  byte_length = 4
}

# Create the SUST OJ Project
resource "digitalocean_project" "sustoj_project" {
  name        = "SUST OJ"
  description = "Production environment for SUST OJ"
  purpose     = "Web Application"
  environment = "Production"
}

resource "digitalocean_project_resources" "project_assignment" {
  project = digitalocean_project.sustoj_project.id
  resources = [
    digitalocean_kubernetes_cluster.k8s_cluster.urn,
    digitalocean_database_cluster.postgres.urn,
    digitalocean_database_cluster.valkey.urn,
    digitalocean_spaces_bucket.sustoj_assets.urn
  ]
}
