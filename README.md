# ToggleMaster — PosTech DevOps, Tech Challenge Fase 4

Fase 4: **Observabilidade Total e Resposta Ativa**. Este repositório parte da base da
[fase 3](https://github.com/stefersonpatake/postech-fase-3) (5 microsserviços, Terraform, CI com
DevSecOps, EKS + ArgoCD) e adiciona monitoramento, instrumentação, APM, alertas e self-healing.

### O problema

O `evaluation-service` passou a falhar silenciosamente. O HPA escalou os pods para compensar e o
consumo de recursos disparou. A equipe levou 6 horas para ser avisada pelos usuários e mais 4 horas
para achar a causa raiz nos logs espalhados pelos pods.

### O que entra de novo na fase 4

Legenda: ✅ pronto no repositório · 🚧 em andamento · ⏳ a fazer

| Requisito do enunciado | Como | Onde | Status |
|---|---|---|---|
| **1. Prometheus, Loki e Grafana** via Helm no GitOps | Applications ArgoCD (app-of-apps) no namespace `monitoring` | [`gitops/apps/observability/`](gitops/apps/observability/) | ✅ (falta validar no cluster) |
| **1. Dashboard customizado**: recursos do cluster, taxa de requisições, logs em tempo real | Dashboard "ToggleMaster: visão geral", versionado como ConfigMap | [`dashboards/togglemaster-overview.json`](gitops/apps/observability/dashboards/togglemaster-overview.json) | ✅ (req/s depende do item 3) |
| **2. OTel Collector** como peça central de métricas, logs e traces | Agent (DaemonSet: logs dos pods → Loki) e gateway (Deployment: OTLP dos serviços → Prometheus, Loki e APM) | [`applications/otel-collector-*.yaml`](gitops/apps/observability/applications/) | ✅ (falta validar no cluster) |
| **3. Instrumentação** dos 5 serviços com bibliotecas OpenTelemetry | Go: SDK + `otelhttp` + `otelsql` e spans manuais de Redis/SQS; Python: SDK + instrumentação de Flask, requests, psycopg2 e botocore. O traceparent atravessa HTTP e a fila SQS (evaluation → analytics) | `telemetry.go`/`telemetry.py` de cada serviço | 🚧 (código pronto, falta validar no cluster) |
| **3. APM (New Relic)**: trace distribuído do `evaluation-service` e service map dos 5 serviços | Gateway OTel exporta os traces por OTLP nativo para o New Relic; license key via External Secrets | [`otel-collector-gateway.yaml`](gitops/apps/observability/applications/otel-collector-gateway.yaml) | 🚧 (falta a license key) |
| **4. Alerta inteligente** (ex.: 5xx do `auth-service` > 5%) | Regra "Taxa de 5xx alta" no Grafana: fração de spans de servidor com 5xx > 5% por 1 min, por serviço (vale para os 5) | [`alerting/togglemaster-alerting.yaml`](gitops/apps/observability/alerting/togglemaster-alerting.yaml) | 🚧 (testado num Grafana local, falta o cluster) |
| **4. Incidente** no PagerDuty e **ChatOps** no Discord | Contact point `togglemaster-incidentes` com PagerDuty e Discord (mensagem com serviço, valor, início e runbook); credenciais via Secrets Manager + External Secrets | mesmo arquivo | 🚧 (faltam as contas e as chaves) |
| **4. Self-healing** | O mesmo contact point chama a API do GitHub (`repository_dispatch`); o workflow valida o serviço, faz `kubectl rollout restart`, espera o rollout e avisa no Discord | [`self-healing.yml`](.github/workflows/self-healing.yml), [`runbooks/5xx.md`](runbooks/5xx.md) | 🚧 (falta o token do GitHub) |

Mudanças na base herdada da fase 3:
- Node group de **3 para 4 nós** t3.medium (máx. 5): a stack de observabilidade soma ~13 pods e a
  t3.medium aceita 17 pods por nó.
- ArgoCD, SonarCloud e o script de sincronização do GitHub apontam para este repositório.
- Go 1.25 → 1.26 (Dockerfiles e CI): as bibliotecas atuais do OpenTelemetry exigem Go 1.26.

## Observabilidade (fase 4)

```
                       ┌──────────────── namespace monitoring ────────────────┐
 5 serviços ──OTLP──►  │ otel-collector-gateway ─┬─ traces ─► spanmetrics ─► Prometheus
 (SDK OpenTelemetry)   │                         ├─ traces ─────────────────► New Relic (APM)
                       │                         ├─ métricas ───────────────► Prometheus
                       │                         └─ logs ───────────────────► Loki
 stdout dos pods ───►  │ otel-collector-agent (DaemonSet) ─── logs ─────────► Loki
 kubelet, cAdvisor,    │                                                      │
 kube-state-metrics ─► │ ──────────────────── scrape ───────────────────────► Prometheus
                       └──────────────────────────────────────────────────────┘
 Grafana lê Prometheus + Loki: dashboard e regra de alerta.
 Alerta ─► PagerDuty · Discord · webhook ─► GitHub Action ─► kubectl rollout restart
```

Acesso ao Grafana:

```bash
kubectl -n monitoring port-forward svc/kube-prometheus-stack-grafana 3000:80   # http://localhost:3000
```

Detalhes da stack em [`gitops/apps/observability/README.md`](gitops/apps/observability/README.md).

## Base herdada da fase 3

| Requisito (fase 3) | Onde está |
|---|---|
| **IaC (Terraform)**: VPC, EKS, 3 RDS, ElastiCache, DynamoDB, SQS, 5 ECR; 2 buckets S3 com `use_lockfile=true` e criptografados | [`terraform/`](terraform/) |
| **CI & DevSecOps (GitHub)**: build, testes, lint, SCA, SAST, scan de imagem, push no ECR; bloqueio em vulnerabilidade crítica | [`.github/workflows/`](.github/workflows/) |
| **GitOps**: manifestos Kubernetes separados, ArgoCD com sync automático, CI atualizando a tag da imagem | [`gitops/`](gitops/), [`terraform/platform/`](terraform/platform/) |

### Arquitetura

```
                 Desenvolvedor
                      │ Pull Request / merge na main
                      ▼
        ┌──────────── GitHub ────────────┐
        │  código dos serviços           │
        │  .github/workflows (CI)        │──► Build & Test ─► Lint ─► Security (Trivy, gosec/bandit)
        │  gitops/apps/<serviço>/ ◄──────┼─── commit da nova tag ◄── Docker build + Trivy image ─► ECR
        └───────────────┬────────────────┘
                        │ ArgoCD monitora gitops/ (ApplicationSet)
                        ▼
  ┌──────────────────────── AWS (Terraform) ───────────────────────────┐
  │  VPC: 2 subnets públicas (ALB, NAT) + 2 privadas                   │
  │                                                                    │
  │  Internet ─► ALB ─► EKS (4 nós, subnets privadas)                  │
  │                      ├─ auth-service ───────► RDS PostgreSQL       │
  │                      ├─ flag-service ───────► RDS PostgreSQL       │
  │                      ├─ targeting-service ──► RDS PostgreSQL       │
  │                      ├─ evaluation-service ─► ElastiCache Redis    │
  │                      │                    └─► SQS ─┐               │
  │                      └─ analytics-service ◄────────┘─► DynamoDB    │
  │                                                                    │
  │  Plataforma no cluster: ArgoCD · External Secrets · ALB Controller │
  │  Secrets Manager ─► External Secrets ─► Secret do Kubernetes       │
  └────────────────────────────────────────────────────────────────────┘
```

### Pipeline de cada microsserviço

```
Build & Unit Test ─┐
                   ├─► Security Scan ─► Docker Build, Scan & Push ─► GitOps (tag)
Lint ──────────────┘
```
| Estágio | Go | Python |
|---|---|---|
| Build & Unit Test | `go build`, `go test` | `pytest` |
| Lint | `golangci-lint` | `flake8` |
| SCA | Trivy `fs` | Trivy `fs` |
| SAST | `gosec` + SonarCloud | `bandit` + SonarCloud |
| Container scan | Trivy `image` | Trivy `image` |
| Publicação | ECR, tag `v1.0.0-<sha7>` | idem |
| GitOps | commit da tag em `gitops/apps/<serviço>/kustomization.yaml` | idem |
**Regra de bloqueio:** vulnerabilidade CRITICAL (Trivy) ou de severidade HIGH (gosec/bandit)
interrompe o pipeline; a imagem não é publicada. O pipeline roda em todo Pull Request e em push na
`main`; a publicação e o GitOps só acontecem na `main`.



## Estrutura

```
postech-fase-4/
├── auth-service/  evaluation-service/                    # Go
├── flag-service/  targeting-service/  analytics-service/ # Python (Flask)
├── terraform/
│   ├── bootstrap/     # bootstrap.sh: bucket S3 do state
│   ├── modules/       # network, eks, rds, elasticache, dynamodb, sqs, ecr, secrets
│   ├── infra/         # camada 1: rede, cluster, dados, mensageria, repositórios, segredos
│   └── platform/      # camada 2: ALB Controller, External Secrets, ArgoCD (Helm)
├── gitops/apps/<serviço>/   # manifestos Kustomize; a tag da imagem fica em kustomization.yaml
├── gitops/apps/observability/   # fase 4: Prometheus, Grafana, Loki, OTel Collector, dashboard
├── .github/workflows/       # _ci-go.yml, _ci-python.yml, <serviço>.yml, sonarcloud.yml
└── scripts/                 # subir/derrubar ambiente, bootstrap e testes
```


## Como subir o ambiente

Pré-requisitos: 
* `terraform` ≥ 1.10
* `aws`
* `kubectl`
* `helm`
* `gh`
* Credenciais do AWS Academy em `~/.aws/credentials`.

```bash
./scripts/infra-up.sh                      # bucket de state + terraform/infra + terraform/platform (~20 min)
./scripts/sync-gh-secrets.sh               # credenciais do Academy para o GitHub Actions
for s in auth flag targeting evaluation analytics; do gh workflow run $s-service.yml; done
                                           # CI publica as imagens e atualiza gitops/; ArgoCD faz o deploy
./scripts/bootstrap-service-api-key.sh     # emite a chave de serviço do evaluation-service
./scripts/test-services.sh                 # teste ponta a ponta pelo ALB
```

ArgoCD (UI):

```bash
kubectl -n argocd get secret argocd-initial-admin-secret -o jsonpath='{.data.password}' | base64 -d; echo
kubectl -n argocd port-forward svc/argocd-server 8080:80     # http://localhost:8080 — usuário admin
```

Derrubar tudo (o bucket de state é preservado):

```bash
./scripts/infra-down.sh
```

Desenvolvimento local, sem AWS: `docker compose up --build`.

## Decisões principais

| Tema | Decisão |
|---|---|
| Conta AWS | AWS Academy: nenhum recurso de IAM é criado; EKS e nós usam a `LabRole` via data source |
| State | S3 com `use_lockfile`; um state por camada (`infra`, `platform`) |
| Acesso AWS dos pods | Role do nó via IMDS (Academy não permite IRSA/Pod Identity): sem credenciais estáticas no cluster |
| Segredos | Senhas geradas pelo Terraform → Secrets Manager → External Secrets Operator. Nada sensível no Git |
| GitOps | Pasta `gitops/` no monorepo, Kustomize, ArgoCD `ApplicationSet` (uma Application por pasta) com auto-sync, prune e self-heal |
| Entrada | Um único ALB para os 5 serviços, com roteamento e reescrita por caminho |
| Observabilidade no GitOps (fase 4) | A pasta `gitops/apps/observability/` é pega pelo mesmo ApplicationSet e cria as Applications Helm (app-of-apps); nada muda no Terraform |
| OTel Collector (fase 4) | Agent em DaemonSet para logs e gateway com 1 réplica para OTLP; 1 réplica para o spanmetrics não duplicar séries |
| APM (fase 4) | New Relic: recebe OTLP nativo, então o Collector continua 100% OpenTelemetry (trocar de APM é trocar um exporter); conta gratuita sem prazo |
| Incidentes e ChatOps (fase 4) | PagerDuty (a Atlassian encerrou a venda do OpsGenie e vai descontinuá-lo) e Discord (webhook gratuito) |
| Propagação do trace (fase 4) | W3C Trace Context em todos os serviços; na fila SQS o traceparent vai nos atributos da mensagem e o analytics-service continua o trace |
| Armazenamento (fase 4) | Sem EBS CSI driver no cluster: Prometheus e Loki em emptyDir, retenção de 3 dias (ambiente de demonstração) |
