package main

// Instrumentação OpenTelemetry (fase 4).
//
// Traces e métricas saem por OTLP/gRPC para o OTel Collector gateway, que
// roteia os traces para o New Relic e as métricas para o Prometheus. Logs
// continuam no stdout e são coletados pelo OTel Collector agent.
//
// A configuração vem das variáveis padrão do OpenTelemetry, definidas no
// Deployment: OTEL_SERVICE_NAME, OTEL_EXPORTER_OTLP_ENDPOINT,
// OTEL_RESOURCE_ATTRIBUTES. Sem OTEL_EXPORTER_OTLP_ENDPOINT (testes, dev
// local) a telemetria fica desligada e os providers globais são no-op.

import (
	"context"
	"errors"
	"log"
	"os"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// initTelemetry configura os providers globais e devolve a função que os
// encerra (descarregando o que estiver em buffer) no desligamento do serviço.
func initTelemetry(ctx context.Context) (func(context.Context) error, error) {
	// W3C Trace Context: o mesmo formato que as bibliotecas Python usam, para o
	// trace atravessar Go -> Python sem quebrar.
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{}, propagation.Baggage{},
	))

	if os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") == "" {
		log.Println("OTEL_EXPORTER_OTLP_ENDPOINT não definida: telemetria desligada.")
		return func(context.Context) error { return nil }, nil
	}

	// resource.Default() já lê OTEL_SERVICE_NAME e OTEL_RESOURCE_ATTRIBUTES.
	res, err := resource.Merge(resource.Default(), resource.Environment())
	if err != nil {
		return nil, err
	}

	traceExp, err := otlptracegrpc.New(ctx)
	if err != nil {
		return nil, err
	}
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(traceExp),
		sdktrace.WithResource(res),
	)
	otel.SetTracerProvider(tp)

	metricExp, err := otlpmetricgrpc.New(ctx)
	if err != nil {
		return nil, err
	}
	mp := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(metricExp, sdkmetric.WithInterval(15*time.Second))),
		sdkmetric.WithResource(res),
	)
	otel.SetMeterProvider(mp)

	log.Println("Telemetria OpenTelemetry ligada (OTLP).")
	return func(ctx context.Context) error {
		return errors.Join(tp.Shutdown(ctx), mp.Shutdown(ctx))
	}, nil
}
