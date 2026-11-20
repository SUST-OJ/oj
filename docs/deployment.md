# Deployment

The reference deployment runs on DigitalOcean Kubernetes (DOKS). Terraform provisions the infrastructure and Kubernetes secrets, and a GitHub Actions workflow builds the images and rolls them out. You can adapt the manifests in `deploy/kubernetes` to any Kubernetes cluster.

```mermaid
flowchart TB
    subgraph DO[DigitalOcean · VPC]
        subgraph K8s[DOKS cluster]
            subgraph Web[web node pool]
                NGINX[ingress-nginx<br/>hostNetwork] --> FE[sustoj-frontend]
                NGINX -->|/api| BE[sustoj-backend]
                BE --> RMQ[(RabbitMQ)]
                BE --> VK[(Valkey)]
                OTEL[OTel collector]
            end
            subgraph Judge[judge node pool · taint role=judge]
                JD[sustoj-judge]
            end
            RMQ --> JD
            JD --> BE
            CM[cert-manager]
        end
        PG[(Managed PostgreSQL)]
    end
    BE --> PG
    BE --> R2[(S3-compatible storage)]
    GH[GitHub Actions] -->|push images| GHCR[(ghcr.io)]
    GHCR --> K8s
```

## What gets deployed

| Resource | Where it's defined |
|---|---|
| VPC, DOKS cluster with a web node pool | `deploy/terraform/main.tf` |
| Dedicated judge node pool (labelled and tainted `role=judge`) | `deploy/terraform/main.tf` |
| Managed PostgreSQL cluster, database and user | `deploy/terraform/main.tf` |
| Firewall for ports 80 and 443 and ICMP on worker nodes | `deploy/terraform/main.tf` |
| ingress-nginx and cert-manager Helm releases | `deploy/terraform/k8s_ingress.tf` |
| `sustoj` namespace and `sustoj-secrets` Secret (DB DSN, generated judge secret, S3 and SMTP credentials) | `deploy/terraform/k8s_secrets.tf` |
| Deployments for the frontend, backend and judge, plus HPAs | `deploy/kubernetes/{frontend,backend,judge,hpa}.yaml` |
| RabbitMQ StatefulSet, Valkey, OTel collectors | `deploy/kubernetes/{rabbitmq,valkey,otel}.yaml` |
| Non-secret configuration | `deploy/kubernetes/configmap.yaml` |
| Ingress and Let's Encrypt `ClusterIssuer` | `deploy/kubernetes/{ingress,cluster-issuer}.yaml` |

## 1. Provision infrastructure with Terraform

Terraform state lives in an S3-compatible bucket (DigitalOcean Spaces by default). Create the bucket first, then initialise:

```bash
cd deploy/terraform
terraform init \
  -backend-config="bucket=<state-bucket>" \
  -backend-config="key=sustoj/terraform.tfstate" \
  -backend-config="access_key=<spaces-access-key>" \
  -backend-config="secret_key=<spaces-secret-key>"
```

Put your variables in a `terraform.tfvars` file. `*.tfvars` and `*.tfstate` are git-ignored; keep it that way.

| Variable | Default | Description |
|---|---|---|
| `do_token` | required | DigitalOcean API token |
| `spaces_access_key` / `spaces_secret_key` | `""` | Spaces credentials for the provider |
| `region` | `sgp1` | DigitalOcean region |
| `cluster_name` | `sustoj-cluster` | DOKS cluster name (the CI workflow uses the same name) |
| `node_size` / `node_count` | `s-2vcpu-4gb` / `1` | Web node pool |
| `judge_node_size` | `s-2vcpu-2gb` | Dedicated judge node |
| `db_size` | `db-s-1vcpu-1gb` | Managed PostgreSQL size |
| `s3_access_key` / `s3_secret_key` / `s3_bucket_name` | required | Object storage used by the backend |
| `smtp_host` / `smtp_port` / `smtp_sender` | SendGrid defaults | Outgoing mail |
| `smtp_username` / `smtp_password` | required | SMTP credentials |

```bash
terraform plan
terraform apply
```

## 2. Configure the cluster

Before the first rollout, edit the files in `deploy/kubernetes` for your environment:

- `configmap.yaml`: set `FRONTEND_URL`, `S3_ENDPOINT` and `S3_REGION`.
- `ingress.yaml`: replace the host with your domain. Requests to `/api/*` go to the backend with the prefix stripped; everything else goes to the frontend.
- `frontend.yaml`: set `PUBLIC_API_URL` to `https://<your-domain>/api`.
- `cluster-issuer.yaml`: set the email address Let's Encrypt should use for expiry notices.
- Image references: the manifests pull `ghcr.io/sust-oj/oj/*`. If you deploy from a fork, change the image names.

The deployments pull images using an image pull secret named `ghcr-secret`. Create it once with a GitHub token that has `read:packages`:

```bash
kubectl create secret docker-registry ghcr-secret \
  --namespace sustoj \
  --docker-server=ghcr.io \
  --docker-username=<github-user> \
  --docker-password=<token-with-read-packages>
```

## 3. Continuous deployment

> [!NOTE]
> The reference deployment has been taken down, so the deploy workflow is currently disabled in the repository's GitHub Actions settings. Re-enable it there (or with `gh workflow enable`) after re-provisioning.

`.github/workflows/deploy.yml` builds and deploys the stack. When enabled, it runs on every push to the `prod` branch. It:

1. checks out the repository with submodules
2. builds the backend, frontend and judge images and pushes them to GHCR with the `latest` tag, using the GitHub Actions cache
3. fetches the cluster kubeconfig with `doctl`
4. runs `kubectl apply -f deploy/kubernetes/`, then restarts the three deployments so they pull the new images

It needs one repository secret, `DIGITALOCEAN_ACCESS_TOKEN`. `GITHUB_TOKEN` is used to push images.

To release, merge `main` into `prod`:

```bash
git push origin main:prod
```

## Operational notes

- **Migrations** run automatically when a backend pod starts (`goose up` in the image entrypoint).
- **The judge needs a privileged pod** with cgroups v2 so the sandbox can create cgroups and namespaces. Keep it on the dedicated, tainted node pool.
- **Judge secret.** Terraform generates `JUDGE_SERVER_SECRET` with `random_password` and both the backend and the judge read it from `sustoj-secrets`.
- **API docs are off in production.** `APP_ENV=production` disables the Swagger and Scalar endpoints. Never set `APP_ENV=development` on a public deployment.
- **Trusted proxies.** If the backend sits behind a load balancer, set `TRUSTED_PROXIES` so per-IP rate limits see real client addresses.
