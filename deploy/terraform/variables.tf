variable "do_token" {
  description = "DigitalOcean Personal Access Token"
  type        = string
  sensitive   = true
}

variable "spaces_access_key" {
  description = "DigitalOcean Spaces Access Key"
  type        = string
  sensitive   = true
  default     = ""
}

variable "spaces_secret_key" {
  description = "DigitalOcean Spaces Secret Key"
  type        = string
  sensitive   = true
  default     = ""
}

variable "region" {
  description = "DigitalOcean region"
  type        = string
  default     = "sgp1"
}

variable "cluster_name" {
  description = "Name of the Kubernetes cluster"
  type        = string
  default     = "sustoj-cluster"
}

variable "node_size" {
  description = "Size of the web worker node"
  type        = string
  default     = "s-2vcpu-4gb" # $24/mo web node
}

variable "judge_node_size" {
  description = "Size of the dedicated judge worker node"
  type        = string
  default     = "s-2vcpu-2gb" # $12/mo dedicated judge node
}

variable "node_count" {
  description = "Number of worker nodes"
  type        = number
  default     = 1
}

variable "db_size" {
  description = "Size of the PostgreSQL database"
  type        = string
  default     = "db-s-1vcpu-1gb"
}


variable "smtp_host" {
  description = "SMTP Host for sending emails"
  type        = string
  default     = "smtp.sendgrid.net"
}

variable "smtp_port" {
  description = "SMTP Port for sending emails"
  type        = string
  default     = "587"
}

variable "smtp_sender" {
  description = "Email address to send from"
  type        = string
  default     = "noreply@sustoj.axcerus.com"
}
