

# Generate a strong random secret for the Judge server authentication
resource "random_password" "judge_secret" {
  length  = 64
  special = false
}

# Ensure the namespace exists before injecting secrets
resource "kubernetes_namespace" "sustoj" {
  metadata {
    name = "sustoj"
  }
}

# Automatically sync Terraform-managed database credentials into Kubernetes!
resource "kubernetes_secret" "sustoj_secrets" {
  metadata {
    name      = "sustoj-secrets"
    namespace = kubernetes_namespace.sustoj.metadata[0].name
  }

  data = {
    # Managed Databases private URIs
    DB_DSN     = "postgresql://${digitalocean_database_cluster.postgres.user}:${digitalocean_database_cluster.postgres.password}@${digitalocean_database_cluster.postgres.private_host}:${digitalocean_database_cluster.postgres.port}/${digitalocean_database_db.sustoj_db.name}?sslmode=require"
    REDIS_ADDR = digitalocean_database_cluster.valkey.private_uri

    # Internal auth
    JUDGE_SERVER_SECRET = random_password.judge_secret.result

    # S3 Spaces Credentials (These must be provided via terraform.tfvars since DO API keys are account-level)
    S3_ACCESS_KEY  = var.spaces_access_key
    S3_SECRET_KEY  = var.spaces_secret_key
    S3_BUCKET_NAME = digitalocean_spaces_bucket.sustoj_assets.name

    # SMTP Credentials (To be filled by you via variables)
    SMTP_HOST     = var.smtp_host
    SMTP_PORT     = var.smtp_port
    SMTP_SENDER   = var.smtp_sender
    SMTP_USERNAME = var.smtp_username
    SMTP_PASSWORD = var.smtp_password
  }

  type = "Opaque"
}

# Add the required variables for the secrets
variable "spaces_access_key" {
  description = "DigitalOcean Spaces Access Key"
  type        = string
  sensitive   = true
}

variable "spaces_secret_key" {
  description = "DigitalOcean Spaces Secret Key"
  type        = string
  sensitive   = true
}

variable "smtp_username" {
  description = "SMTP Username for emails"
  type        = string
  sensitive   = true
  default     = "mailpit"
}

variable "smtp_password" {
  description = "SMTP Password for emails"
  type        = string
  sensitive   = true
  default     = "mailpit"
}
