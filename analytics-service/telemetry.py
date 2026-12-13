"""
Instrumentação OpenTelemetry (fase 4).

Traces e métricas saem por OTLP/gRPC para o OTel Collector gateway, que roteia os
traces para o New Relic e as métricas para o Prometheus. Logs continuam no stdout
e são coletados pelo OTel Collector agent.

A configuração vem das variáveis padrão do OpenTelemetry, definidas no
Deployment: OTEL_SERVICE_NAME, OTEL_EXPORTER_OTLP_ENDPOINT, OTEL_RESOURCE_ATTRIBUTES.
Sem OTEL_EXPORTER_OTLP_ENDPOINT (testes, dev local) nada é ligado e a API do
OpenTelemetry fica no modo no-op.

O setup roda no import do app.py. Com o Gunicorn sem --preload, o app é importado
dentro do worker, depois do fork: as threads de exportação nascem no processo
certo (o problema conhecido do opentelemetry-instrument com Gunicorn não ocorre).
"""
import logging
import os

log = logging.getLogger(__name__)


def setup_telemetry():
    """ Configura os providers globais e instrumenta as bibliotecas de I/O.

    Precisa rodar antes de abrir conexões (pool do PostgreSQL, clientes boto3),
    para que elas já nasçam instrumentadas.
    """
    if not os.getenv("OTEL_EXPORTER_OTLP_ENDPOINT"):
        log.info("OTEL_EXPORTER_OTLP_ENDPOINT não definida: telemetria desligada.")
        return False

    from opentelemetry import metrics, trace
    from opentelemetry.exporter.otlp.proto.grpc.metric_exporter import OTLPMetricExporter
    from opentelemetry.exporter.otlp.proto.grpc.trace_exporter import OTLPSpanExporter
    from opentelemetry.sdk.metrics import MeterProvider
    from opentelemetry.sdk.metrics.export import PeriodicExportingMetricReader
    from opentelemetry.sdk.resources import Resource
    from opentelemetry.sdk.trace import TracerProvider
    from opentelemetry.sdk.trace.export import BatchSpanProcessor

    # Resource.create() lê OTEL_SERVICE_NAME e OTEL_RESOURCE_ATTRIBUTES.
    resource = Resource.create()

    tracer_provider = TracerProvider(resource=resource)
    tracer_provider.add_span_processor(BatchSpanProcessor(OTLPSpanExporter()))
    trace.set_tracer_provider(tracer_provider)

    reader = PeriodicExportingMetricReader(OTLPMetricExporter(), export_interval_millis=15000)
    metrics.set_meter_provider(MeterProvider(resource=resource, metric_readers=[reader]))

    _instrument_libraries()
    log.info("Telemetria OpenTelemetry ligada (OTLP).")
    return True


def _instrument_libraries():
    """ Instrumenta só as bibliotecas que o serviço usa. """
    try:
        import requests  # noqa: F401
        from opentelemetry.instrumentation.requests import RequestsInstrumentor
        # Chamadas ao auth-service: injeta o traceparent e cria span de cliente.
        RequestsInstrumentor().instrument()
    except ImportError:
        pass

    try:
        import psycopg2  # noqa: F401
        from opentelemetry.instrumentation.psycopg2 import Psycopg2Instrumentor
        # skip_dep_check: o pacote instalado é o psycopg2-binary, que o
        # instrumentador não reconhece pelo nome, mas é o mesmo módulo psycopg2.
        Psycopg2Instrumentor().instrument(skip_dep_check=True)
    except ImportError:
        pass

    try:
        import botocore  # noqa: F401
        from opentelemetry.instrumentation.botocore import BotocoreInstrumentor
        # SQS e DynamoDB do analytics-service.
        BotocoreInstrumentor().instrument()
    except ImportError:
        pass


def instrument_flask(app):
    """ Um span de servidor por requisição, continuando o trace de quem chamou.
    O /health fica de fora para não poluir os traces com as probes. """
    if not os.getenv("OTEL_EXPORTER_OTLP_ENDPOINT"):
        return
    from opentelemetry.instrumentation.flask import FlaskInstrumentor
    FlaskInstrumentor().instrument_app(app, excluded_urls="health")
