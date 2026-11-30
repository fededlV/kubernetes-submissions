# Ping-pong

Servidor HTTP en Go con un contador **en memoria** (se reinicia si se reinicia el pod).

- `GET /pingpong`: responde `pong N` e incrementa el contador. Expuesto por el Ingress.
- `GET /pings`: responde solo el número de pongs (`N`) **sin** incrementarlo.
  Lo usa "Log output" desde dentro del cluster vía `http://ping-pong-svc:2345/pings`.

El puerto se toma de la variable de entorno `PORT` (por defecto 3000).

```
browser ──GET /pingpong──▶ ping-pong
browser ──GET /─────────▶ log-output ──GET /pings──▶ ping-pong
```

## Run locally
```
PORT=3000 go run .
curl http://localhost:3000/pingpong   # pong 0
curl http://localhost:3000/pingpong   # pong 1
curl http://localhost:3000/pings      # 2
```

## Image
```
docker build -t fededlv/ping-pong:2.1 .
docker push fededlv/ping-pong:2.1
```

## Deploy in Kubernetes (k3d)
Comparte el Ingress con "Log output": `/` va a log-output y `/pingpong` a ping-pong.
El Ingress está en `log-output/manifests/ingress.yaml`.
```
kubectl apply -f manifests/
kubectl apply -f ../log-output/manifests/
kubectl get pods,svc,ing
curl http://localhost:8081/pingpong
```

## Clean up
```
kubectl delete -f manifests/
```