# Ping-pong

Servidor HTTP en Go con un contador guardado en **PostgreSQL**. El valor se conserva aunque se reinicien la app o la base.

- `GET /pingpong`: responde `pong N` e incrementa el contador. Expuesto por el Ingress.
- `GET /pings`: responde solo el número de pongs, **sin** incrementarlo. Lo usa "Log output".

Postgres corre como StatefulSet de una réplica, con un volumen creado por `local-path`.

## Environment variables
`PORT`, `POSTGRES_HOST`, `POSTGRES_PORT`, `POSTGRES_USER`, `POSTGRES_DB` y `POSTGRES_PASSWORD` (esta última sale del Secret `postgres-secret`).

## Image
```
docker build -t fededlv/ping-pong:2.7 .
docker push fededlv/ping-pong:2.7
```

## Deploy in Kubernetes
El Secret no está en el repositorio: hay que crearlo antes.
```
kubectl create secret generic postgres-secret -n exercises --from-literal=POSTGRES_PASSWORD=<password>
kubectl apply -f manifests/
curl http://localhost:8081/pingpong
```

## Clean up
```
kubectl delete -f manifests/
kubectl delete pvc postgres-data-postgres-stset-0 -n exercises
kubectl delete secret postgres-secret -n exercises
```