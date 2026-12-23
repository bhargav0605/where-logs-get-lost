# shop-api

One Go program that runs as three services: **order → payment → inventory**.
It writes numbered JSON logs to stdout and sends traces and metrics over OTLP.

## Run it locally

```bash
make test
make run
```

`make run` starts all three on ports 8080 to 8082, and the order service sends itself one request per second. To send your own:

```bash
curl -X POST localhost:8080/order -d '{"item":"laptop","quantity":1}'
```

## Run it on kind

Build on the machine that runs the cluster, so the image matches its CPU.

```bash
kubectl apply -f ../otel/agent.yaml -f ../otel/gateway.yaml
kubectl -n otel rollout restart ds/agent deploy/gateway
make load deploy
kubectl -n shop get pods -o wide
```

## Settings

| Variable | Default | What it does |
|---|---|---|
| `ROLE` | `order` | `order`, `payment` or `inventory` |
| `PORT` | `8080` | Port to listen on |
| `NEXT_URL` | empty | Next service to call |
| `NEXT_TIMEOUT` | `2s` | How long to wait for it |
| `ERROR_RATE` | `0.05` | Share of requests that fail |
| `SLOW_RATE` | `0.10` | Share of requests that take 0.5 to 1.5 seconds |
| `TRAFFIC_RPS` | `0` | Orders per second to send to itself (order service only) |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | empty | Where to send traces and metrics |

## Counting lost logs

`seq` goes up by one with every line and starts again when the process restarts, which also changes `run_id`. A missing number within one `run_id` is a lost line, and a repeated one is a duplicate.
