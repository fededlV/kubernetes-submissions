# Log output

Split into two containers running in the same pod, sharing an `emptyDir` volume.
The Ping-pong count is no longer read from a shared volume: it is requested over **HTTP**
from the Ping-pong app through its Service (`http://ping-pong-svc:2345/pings`).

- **log-writer**: generates a random string (UUID) on startup and appends a line
  `timestamp: random-string` to `/usr/src/app/files/output.log` every 5 seconds.
- **log-reader**: on HTTP GET `/` (port 3000) returns the last line of the log plus the
  Ping-pong count fetched from `PINGS_URL` (default `http://ping-pong-svc:2345/pings`):

```
2026-11-21T23:40:12.345Z: 8523ecb1-c716-4cb6-a044-b9e83bb98e43.
Ping / Pongs: 3
```

```
log-output/
├── log-writer/    # Go app that writes the log file
├── log-reader/    # Go app that serves last log line + ping-pong count (HTTP)
└── manifests/     # deployment (2 containers + emptyDir), service, ingress
```

## Run locally
```
cd ../ping-pong && PORT=4000 go run .
cd log-writer && LOG_FILE=../shared/output.log go run .
cd log-reader && LOG_FILE=../shared/output.log PINGS_URL=http://localhost:4000/pings go run .
curl localhost:3000
```

## Images
```
docker build -t fededlv/log-output-writer:2.1 ./log-writer
docker build -t fededlv/log-output-reader:2.1 ./log-reader
docker push fededlv/log-output-writer:2.1
docker push fededlv/log-output-reader:2.1
```

## Deploy in Kubernetes (k3d)
```
kubectl apply -f ../ping-pong/manifests/
kubectl apply -f manifests/
kubectl get pods,svc,ing
curl http://localhost:8081/pingpong
curl http://localhost:8081
```

## Debug pod-to-pod connection
```
kubectl run tmp --rm -it --restart=Never --image=busybox -- wget -qO - http://ping-pong-svc:2345/pings
```

## Clean up
```
kubectl delete -f manifests/
kubectl delete -f ../ping-pong/manifests/
```