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
  version              = data.digitalocean_kubernetes_versions.latest.latest_version
  vpc_uuid             = digitalocean_vpc.sustoj_vpc.id
  registry_integration = true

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

# Grant the sustoj user full access to schemas, tables, and sequences (required for PG 15+)
resource "null_resource" "grant_schema_permissions" {
  depends_on = [
    digitalocean_database_user.sustoj_user,
    digitalocean_database_db.sustoj_db,
  ]

  triggers = {
    user_id = digitalocean_database_user.sustoj_user.id
    db_id   = digitalocean_database_db.sustoj_db.id
  }

  provisioner "local-exec" {
    command = <<-EOT
      PGPASSWORD="${digitalocean_database_cluster.postgres.password}" psql \
        -h ${digitalocean_database_cluster.postgres.host} \
        -p ${digitalocean_database_cluster.postgres.port} \
        -U ${digitalocean_database_cluster.postgres.user} \
        -d ${digitalocean_database_db.sustoj_db.name} \
        "sslmode=require" \
        -c "GRANT ALL ON SCHEMA public TO ${digitalocean_database_user.sustoj_user.name};" \
        -c "GRANT ALL ON SCHEMA ${digitalocean_database_db.sustoj_db.name} TO ${digitalocean_database_user.sustoj_user.name};" \
        -c "GRANT ALL ON ALL TABLES IN SCHEMA public TO ${digitalocean_database_user.sustoj_user.name};" \
        -c "GRANT ALL ON ALL SEQUENCES IN SCHEMA public TO ${digitalocean_database_user.sustoj_user.name};" \
        -c "GRANT ALL ON ALL TABLES IN SCHEMA ${digitalocean_database_db.sustoj_db.name} TO ${digitalocean_database_user.sustoj_user.name};" \
        -c "GRANT ALL ON ALL SEQUENCES IN SCHEMA ${digitalocean_database_db.sustoj_db.name} TO ${digitalocean_database_user.sustoj_user.name};" \
        -c "ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT ALL ON TABLES TO ${digitalocean_database_user.sustoj_user.name};" \
        -c "ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT ALL ON SEQUENCES TO ${digitalocean_database_user.sustoj_user.name};" \
        -c "ALTER DEFAULT PRIVILEGES IN SCHEMA ${digitalocean_database_db.sustoj_db.name} GRANT ALL ON TABLES TO ${digitalocean_database_user.sustoj_user.name};" \
        -c "ALTER DEFAULT PRIVILEGES IN SCHEMA ${digitalocean_database_db.sustoj_db.name} GRANT ALL ON SEQUENCES TO ${digitalocean_database_user.sustoj_user.name};"
    EOT
  }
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

# Assign resources to the SUST OJ Project
data "digitalocean_project" "sustoj_project" {
  name = "SUST OJ"
}

resource "digitalocean_project_resources" "project_assignment" {
  project = data.digitalocean_project.sustoj_project.id
  resources = [
    digitalocean_kubernetes_cluster.k8s_cluster.urn,
    digitalocean_database_cluster.postgres.urn,
    digitalocean_database_cluster.valkey.urn,
    digitalocean_spaces_bucket.sustoj_assets.urn
  ]
}
