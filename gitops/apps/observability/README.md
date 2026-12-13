# Observabilidade (Fase 4)

Stack instalada pelo ArgoCD via Helm, no namespace `monitoring`:

| Application | Chart | Papel |
|---|---|---|
| `kube-prometheus-stack` | prometheus-community/kube-prometheus-stack | Prometheus, Grafana, Alertmanager, kube-state-metrics, node-exporter |
| `loki` | grafana-community/loki (monolítico) | Armazenamento de logs, recebe OTLP em `/otlp` |
| `otel-collector-agent` | open-telemetry/opentelemetry-collector (DaemonSet) | Lê os logs dos pods e envia ao Loki |
| `otel-collector-gateway` | open-telemetry/opentelemetry-collector (Deployment) | Recebe OTLP das aplicações: traces → spanmetrics (+ APM depois), métricas → Prometheus, logs → Loki |

## Como entra no cluster

Esta pasta fica em `gitops/apps/`, então o ApplicationSet `togglemaster` já cria a
Application `observability` para ela (app-of-apps). Ela cria as quatro Applications
acima e o ConfigMap do dashboard. Nada no Terraform muda.

## Fluxo de dados

```
pods (stdout) ──filelog──> otel-collector-agent ──OTLP/HTTP──> Loki
serviços (SDK OTel) ──OTLP──> otel-collector-gateway ─┬─ traces ─> spanmetrics ─> Prometheus (remote write)
                                                      ├─ métricas ─────────────> Prometheus (remote write)
                                                      └─ logs ─────────────────> Loki
kubelet/cAdvisor, kube-state-metrics, node-exporter ──scrape──> Prometheus
Grafana ──> Prometheus + Loki (dashboard "ToggleMaster: visão geral")
```

Endpoint para os serviços: `OTEL_EXPORTER_OTLP_ENDPOINT=http://otel-collector-gateway-opentelemetry-collector.monitoring.svc.cluster.local:4317`

## Acesso

```bash
kubectl -n monitoring port-forward svc/kube-prometheus-stack-grafana 3000:80
# http://localhost:3000  usuário admin / senha prom-operator (trocar)
```

## Dashboard

`dashboards/togglemaster-overview.json`, carregado pelo sidecar do Grafana (pasta ToggleMaster):
- Recursos do cluster: CPU/memória do cluster, nós Ready, restarts, CPU/memória por pod, CPU por nó, réplicas (HPA).
- Tráfego: req/s, % de 5xx e p95 por serviço (spanmetrics) e bytes recebidos por namespace (cAdvisor, funciona sem instrumentação).
- Logs: volume por namespace e painel de logs com busca, refresh de 10 s.

Os painéis de req/s, 5xx e p95 ficam vazios até os serviços estarem instrumentados com OpenTelemetry.

## Alertas e self-healing

`alerting/togglemaster-alerting.yaml` vira um ConfigMap com o label `grafana_alert=1`,
carregado pelo sidecar do Grafana: regra "Taxa de 5xx alta", contact point
`togglemaster-incidentes` (PagerDuty + Discord + webhook para o GitHub) e a política
de notificação. Runbook em [`runbooks/5xx.md`](../../../runbooks/5xx.md).

## Credenciais de serviços externos

O Terraform cria os segredos com valores provisórios (`PENDENTE`). Para ligar cada
integração, grave o valor real e reinicie o pod que o usa:

```bash
# New Relic (chave do tipo INGEST - LICENSE)
aws secretsmanager put-secret-value --secret-id togglemaster/newrelic \
  --secret-string '{"license_key":"<license key>"}'
kubectl -n monitoring rollout restart deploy/otel-collector-gateway-opentelemetry-collector

# PagerDuty (Integration Key de um serviço com integração "Events API v2"),
# Discord (URL do webhook do canal) e GitHub (token fine-grained só deste
# repositório, permissão Contents: read and write, usado no repository_dispatch)
aws secretsmanager put-secret-value --secret-id togglemaster/alerting --secret-string \
  '{"PAGERDUTY_INTEGRATION_KEY":"<chave>","DISCORD_WEBHOOK_URL":"<url>","GITHUB_DISPATCH_TOKEN":"<token>"}'
kubectl -n monitoring rollout restart deploy/kube-prometheus-stack-grafana

# Aviso do resultado do self-healing no Discord (GitHub Actions)
gh secret set DISCORD_WEBHOOK_URL
```

O External Secrets atualiza o Secret do Kubernetes em até 5 minutos; o restart faz o
pod ler o valor novo.
