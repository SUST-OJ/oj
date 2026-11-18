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
  name                 = var.cluster_name
  region               = var.region
  version              = data.digitalocean_kubernetes_versions.latest.latest_version
  vpc_uuid             = digitalocean_vpc.sustoj_vpc.id
  ha                   = false
  registry_integration = false

  node_pool {
    name       = "worker-pool"
    size       = var.node_size
    node_count = var.node_count
  }
}

# Dedicated Judge Node Pool ($12/mo - 2 vCPU, 2GB RAM)
resource "digitalocean_kubernetes_node_pool" "judge_pool" {
  cluster_id = digitalocean_kubernetes_cluster.k8s_cluster.id
  name       = "judge-pool"
  size       = var.judge_node_size
  node_count = 1

  labels = {
    role = "judge"
  }

  taint {
    key    = "role"
    value  = "judge"
    effect = "NoSchedule"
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

# Assign resources to the SUST OJ Project
data "digitalocean_project" "sustoj_project" {
  name = "SUST OJ"
}

resource "digitalocean_project_resources" "project_assignment" {
  project = data.digitalocean_project.sustoj_project.id
  resources = [
    digitalocean_kubernetes_cluster.k8s_cluster.urn,
    digitalocean_database_cluster.postgres.urn
  ]
}

# Allow external access to NGINX (hostNetwork) and ICMP (Ping) on worker nodes
resource "digitalocean_firewall" "sustoj_web_firewall" {
  name = "sustoj-web-firewall"

  tags = ["k8s:${digitalocean_kubernetes_cluster.k8s_cluster.id}"]

  inbound_rule {
    protocol         = "tcp"
    port_range       = "80"
    source_addresses = ["0.0.0.0/0", "::/0"]
  }

  inbound_rule {
    protocol         = "tcp"
    port_range       = "443"
    source_addresses = ["0.0.0.0/0", "::/0"]
  }

  inbound_rule {
    protocol         = "icmp"
    source_addresses = ["0.0.0.0/0", "::/0"]
  }
}

