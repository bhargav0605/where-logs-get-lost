# where-logs-get-lost

Logs, traces and metrics from three simulated zones, through OpenTelemetry collectors and Kafka, into Elasticsearch and Prometheus.

`shop API and pod log files -> agent collectors -> Kafka -> gateway collectors -> Elasticsearch and Prometheus`

| Folder | Runs on | What's in it |
|---|---|---|
| `cluster/` | aether | kind config with three zones, and the inotify limits |
| `kafka/` | aether | Three Kafka brokers (Strimzi), one per zone, and three topics |
| `otel/` | aether | Agent collector (DaemonSet), gateway collector (2 replicas) and Kafka lag monitor |
| `api/` | aether | Shop API in Go: order, payment and inventory, one per zone |
| `prometheus/` | aether | Settings to add to `prometheus.yml` |
| `grafana/` | Grafana | Shop and pipeline dashboard |
| `kibana/` | Kibana | Shop dashboard |
| `macbook/` | MacBook | Elasticsearch and Kibana with Docker Compose |
| `queries/` | Kibana | ES\|QL queries for Discover |

Versions: Kubernetes 1.37.0, OpenTelemetry Collector Contrib 0.167.0, Elasticsearch and Kibana 9.6.0.

Run every command from the root of this folder.

## 0. Install the tools (aether, Arch Linux)

```bash
sudo pacman -S docker kubectl go
sudo systemctl enable --now docker
sudo usermod -aG docker $USER      # then log out and back in
go install sigs.k8s.io/kind@latest
export PATH="$PATH:$HOME/go/bin"   # add this to your shell profile too
```

## 1. Cluster (aether)

```bash
sudo cp cluster/99-kind.conf /etc/sysctl.d/99-kind.conf
sudo sysctl --system

kind create cluster --config cluster/kind-zones.yaml
kubectl wait --for=condition=Ready nodes --all --timeout=120s
kubectl get nodes -L topology.kubernetes.io/zone
```

## 2. Kafka (aether)

```bash
kubectl create namespace kafka
kubectl create -f 'https://strimzi.io/install/latest?namespace=kafka' -n kafka
kubectl -n kafka rollout status deploy/strimzi-cluster-operator --timeout=300s

kubectl apply -f kafka/kafka.yaml
kubectl -n kafka wait kafka/o11y --for=condition=Ready --timeout=300s

kubectl apply -f kafka/topics.yaml
kubectl -n kafka get kafkatopics
```

## 3. Agent collectors (aether)

```bash
kubectl apply -f otel/agent.yaml
kubectl -n otel rollout status ds/agent --timeout=120s
```

Check that logs are reaching Kafka. The numbers are batches, not log lines:

```bash
kubectl -n kafka exec o11y-dual-0 -c kafka -- \
  env KAFKA_HEAP_OPTS=-Xmx128m bin/kafka-get-offsets.sh \
  --bootstrap-server localhost:9092 --topic 'otlp_.*'
```

## 4. Elasticsearch and Kibana (MacBook)

```bash
docker compose -f macbook/docker-compose.yaml up -d
curl http://localhost:9200
ipconfig getifaddr en0
```

Security is switched off, so only run this on a network you trust.

## 5. Gateway collectors (aether)

Put your MacBook's IP in `otel/gateway.yaml` first. Then check that a pod can reach it:

```bash
kubectl run nettest --restart=Never --image=curlimages/curl -- \
  -sS -m 5 -w '\nHTTP %{http_code}\n' http://192.168.0.3:9200
sleep 10
kubectl logs nettest
kubectl delete pod nettest
```

If you see `HTTP 200`:

```bash
kubectl apply -f otel/gateway.yaml
kubectl -n otel rollout status deploy/gateway --timeout=120s
kubectl -n otel get pods -o wide
```

## 6. Check the whole path (MacBook)

```bash
curl 'http://localhost:9200/logs-*/_count?pretty'
```

Then open http://localhost:5601, go to Discover, and paste a query from `queries/` into the ES|QL editor.

## 7. Shop API (aether)

```bash
cd api
make load deploy
kubectl -n shop get pods -o wide
cd ..
```

## 8. Prometheus and Grafana (aether)

Prometheus 3 runs on aether itself, outside the cluster.

1. Add `--web.enable-otlp-receiver` to `PROMETHEUS_ARGS` in `/etc/conf.d/prometheus`.
2. Add the blocks from `prometheus/add-to-prometheus.yml` to `/etc/prometheus/prometheus.yml`.
3. Put aether's IP in the three files in `otel/`, then:

```bash
sudo promtool check config /etc/prometheus/prometheus.yml && sudo systemctl restart prometheus
kubectl apply -f otel/
```

In Grafana, import `grafana/shop-and-pipeline.json`.

## Clean up

```bash
kind delete cluster --name o11y                           # aether
docker compose -f macbook/docker-compose.yaml down -v     # MacBook, also deletes the stored logs
```

## Known limits

- Kafka keeps three copies of each message, but all three zones share one laptop and one disk.
- Every trace is stored. There is no sampling yet.
- Nothing has a password, so only run this on a network you trust.
- Failure handling is configured but not tested yet.
