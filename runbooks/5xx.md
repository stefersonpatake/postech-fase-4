# Runbook: Taxa de 5xx alta

**Alerta:** `Taxa de 5xx alta` (Grafana, pasta ToggleMaster). Dispara quando mais de
5% das requisições de um serviço retornam 5xx por 1 minuto. A fonte são as
métricas `traces_span_metrics_calls_total`, geradas pelo OTel Collector a partir
dos spans de servidor.

## O que acontece sozinho

1. O Grafana abre um incidente no **PagerDuty** e avisa no **Discord**.
2. O mesmo alerta chama a API do GitHub (`repository_dispatch`), que roda o
   workflow [`self-healing`](../.github/workflows/self-healing.yml):
   `kubectl rollout restart deployment/<serviço>` e espera os pods novos ficarem
   prontos. O resultado também vai para o Discord.
3. Se os erros pararem, o alerta volta para *Normal* e o incidente é resolvido.

## Se o alerta continuar disparando depois do restart

O restart resolve falhas do próprio pod (conexões presas, memória, estado
corrompido). Se a causa está numa dependência, ele não resolve. Investigue:

| Passo | Onde |
|---|---|
| Qual endpoint falha e desde quando | Grafana → dashboard "ToggleMaster: visão geral" → Taxa de erro 5xx |
| Mensagem de erro | Painel "Logs ao vivo", filtrando pelo namespace do serviço |
| Em qual dependência o erro nasce (banco, Redis, outro serviço) | New Relic → trace distribuído da requisição com erro |
| Pods reiniciando ou sem recurso | `kubectl -n <namespace> get pods`, `kubectl -n <namespace> describe pod <pod>` |
| Banco do serviço | `aws rds describe-db-instances --query 'DBInstances[].[DBInstanceIdentifier,DBInstanceStatus]'` |

## Disparar o self-healing à mão

```bash
gh workflow run self-healing.yml -f service=auth-service
```
