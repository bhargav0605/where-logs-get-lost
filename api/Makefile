IMAGE   ?= shop-api:0.1.0
CLUSTER ?= o11y

.PHONY: build test run image load deploy

build:
	go build -o bin/shop-api .

test:
	go vet ./...
	go test -race ./...

# Runs all three services locally. Stop with Ctrl+C.
run: build
	@trap 'wait' INT TERM; \
	ROLE=inventory PORT=8082 ./bin/shop-api & \
	ROLE=payment PORT=8081 NEXT_URL=http://localhost:8082/reserve ./bin/shop-api & \
	ROLE=order PORT=8080 NEXT_URL=http://localhost:8081/pay TRAFFIC_RPS=$(or $(RPS),1) ./bin/shop-api & \
	wait

image:
	docker build -t $(IMAGE) .

load: image
	kind load docker-image $(IMAGE) --name $(CLUSTER)

deploy:
	kubectl apply -f k8s/
