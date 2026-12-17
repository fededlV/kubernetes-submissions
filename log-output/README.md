# Log output

Split into two containers running in the same pod, sharing an `emptyDir` volume.
The Ping-pong count is no longer read from a shared volume: it is requested over **HTTP**
from the Ping-pong app through its Service (`http://ping-pong-svc:2345/pings`).

Configuration comes from the **ConfigMap** `log-output-config` (`manifests/configmap.yaml`):

- `information.txt` → mounted as a **volume** in the reader at `/usr/src/app/config/information.txt`
- `MESSAGE` → injected as an **environment variable** in the reader (`configMapKeyRef`)

- **log-writer**: generates a random string (UUID) on startup and appends a line
  `timestamp: random-string` to `/usr/src/app/files/output.log` every 5 seconds.
- **log-reader**: on HTTP GET `/` (port 3000) returns the content of `information.txt`,
  the `MESSAGE` env variable, the last line of the log and the Ping-pong count fetched
  from `PINGS_URL` (default `http://ping-pong-svc:2345/pings`):

```
file content: this text is from file
env variable: MESSAGE=hello world
2026-11-21T23:40:12.345Z: 8523ecb1-c716-4cb6-a044-b9e83bb98e43.
Ping / Pongs: 3
```

```
log-output/
├── log-writer/    # Go app that writes the log file
├── log-reader/    # Go app that serves last log line + ping-pong count (HTTP)
└── manifests/     # configmap, deployment (2 containers + emptyDir + configMap volume), service, ingress
```

## Run locally
```
cd ../ping-pong && PORT=4000 go run .
cd log-writer && LOG_FILE=../shared/output.log go run .
cd log-reader && LOG_FILE=../shared/output.log INFO_FILE=../shared/information.txt MESSAGE="hello world" PINGS_URL=http://localhost:4000/pings go run .
curl localhost:3000
```

## Images
```
docker build -t fededlv/log-output-writer:2.1 ./log-writer
docker build -t fededlv/log-output-reader:2.5 ./log-reader
docker push fededlv/log-output-writer:2.1
docker push fededlv/log-output-reader:2.5
```

## Deploy in Kubernetes (k3d)
```
kubectl apply -f ../ping-pong/manifests/
kubectl apply -f manifests/
kubectl get pods,svc,ing,configmap -n exercises
curl http://localhost:8081/pingpong
curl http://localhost:8081
```

## Debug pod-to-pod connection
```
kubectl run tmp -n exercises --rm -it --restart=Never --image=busybox -- wget -qO - http://ping-pong-svc:2345/pings
```

## Clean up
```
kubectl delete -f manifests/
kubectl delete -f ../ping-pong/manifests/
```