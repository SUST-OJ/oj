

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
    # Managed Database private URI & In-Cluster Valkey
    DB_DSN     = "postgresql://${digitalocean_database_user.sustoj_user.name}:${digitalocean_database_user.sustoj_user.password}@${digitalocean_database_cluster.postgres.private_host}:${digitalocean_database_cluster.postgres.port}/${digitalocean_database_db.sustoj_db.name}?sslmode=require"
    REDIS_ADDR = "sustoj-valkey:6379"

    # Internal auth
    JUDGE_SERVER_SECRET = random_password.judge_secret.result

    # S3 / Cloudflare R2 Credentials
    S3_ACCESS_KEY  = var.s3_access_key
    S3_SECRET_KEY  = var.s3_secret_key
    S3_BUCKET_NAME = var.s3_bucket_name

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
variable "s3_access_key" {
  description = "S3 / Cloudflare R2 Access Key"
  type        = string
  sensitive   = true
  default     = ""
}

variable "s3_secret_key" {
  description = "S3 / Cloudflare R2 Secret Key"
  type        = string
  sensitive   = true
  default     = ""
}

variable "s3_bucket_name" {
  description = "S3 / Cloudflare R2 Bucket Name"
  type        = string
  default     = "sustoj-assets"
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
