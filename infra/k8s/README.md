# Kubernetes deployment

Manifests for running the API and the three workers. Postgres, MongoDB, Redis,
S3, SQS and SES are expected to be managed services (or an operator) outside
this directory; the workloads only receive their connection settings through
`bizmate-config` (non-secrets) and `bizmate-secrets`.

## Layout

| File | What it runs |
|---|---|
| `api-deployment.yaml` + `api-service.yaml` | the HTTP API, 2 replicas, `/health` probes |
| `workflow-worker-deployment.yaml` | executes workflow runs from SQS and owns the scheduler |
| `agent-worker-deployment.yaml` | executes agent runs from SQS |
| `thumbnail-worker-deployment.yaml` | renders thumbnails from S3 events |
| `migrate-job.yaml` | applies the embedded goose migrations before a rollout |
| `configmap.yaml` / `secret.example.yaml` | shared settings / the secret shape to create |

## Deploy

```bash
# 1. Build and push the image (prod.Dockerfile ships every binary)
docker build -f prod.Dockerfile -t registry.example.com/bizmate:1.0.0 .
docker push registry.example.com/bizmate:1.0.0

# 2. Create the secret once (never commit real values)
kubectl -n bizmate create secret generic bizmate-secrets \
  --from-literal=POSTGRES_URI=... --from-literal=SESSION_SECRET=... # etc

# 3. Apply the base
kubectl apply -k infra/k8s

# 4. On every release: migrate first, then roll the workloads
kubectl -n bizmate delete job bizmate-migrate --ignore-not-found
kubectl apply -k infra/k8s
kubectl -n bizmate wait --for=condition=complete job/bizmate-migrate --timeout=10m
kubectl -n bizmate rollout restart deployment/bizmate-api deployment/bizmate-workflow-worker deployment/bizmate-agent-worker deployment/bizmate-thumbnail-worker
```

Migrations are applied by `/app/migrate` from the same image, so the Job and the
pods can never disagree about the schema version. Keep migrations
expand/contract compatible so old and new pods can run side by side during the
rollout.

## Before going live

- Replace `bizmate:latest` (or the kustomize `newTag`) with a real tag.
- Put an ingress/load balancer with TLS in front of `bizmate-api`.
- Set `TRUSTED_PROXIES` to the ingress pod CIDR so rate limiting sees real
  client IPs (`internal/platform/env/config.go` refuses to start in production without it).
- Keep `REDIS_URL` set: rate limits, throttles and OAuth handshakes are shared
  across replicas through it.
- Prefer IRSA / workload identity over static AWS keys in the secret.
