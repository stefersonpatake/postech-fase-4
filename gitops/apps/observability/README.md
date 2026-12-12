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
