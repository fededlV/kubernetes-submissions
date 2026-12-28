# Todo backend

Servicio en Go que guarda los todos del proyecto en **PostgreSQL**. Se conservan aunque se reinicien el backend o la base.

| Método | Path     | Body                | Respuesta                                      |
|--------|----------|---------------------|------------------------------------------------|
| GET    | `/todos` | —                   | `200` `[{"id":1,"content":"..."}]`             |
| POST   | `/todos` | `{"content":"..."}` | `201` `{"id":1,"content":"..."}` / `400`       |

Si la base no está disponible, responde `503`. El largo máximo de `content` sale de `TODO_MAX_LENGTH`.

```
browser ──/todos──▶ Ingress ──▶ todo-backend-svc ──▶ todo-backend ──▶ todo-db-svc ──▶ Postgres
```

## Configuration
- ConfigMap `todo-backend-config`: `TODO_MAX_LENGTH`, `MAX_BODY_BYTES`
- ConfigMap `todo-db-config`: `POSTGRES_HOST`, `POSTGRES_PORT`, `POSTGRES_USER`, `POSTGRES_DB`
- Secret `todo-db-secret`: `POSTGRES_PASSWORD` (no está en el repositorio)

## Wikipedia reminder (CronJob)
Cada hora, `wikipedia-todo-cronjob` pide un artículo aleatorio a Wikipedia y crea el todo `Read <URL>`.
Para ejecutarlo sin esperar:
```
kubectl create job wikipedia-test --from=cronjob/wikipedia-todo-cronjob -n project
kubectl logs job/wikipedia-test -n project
```

## Image
```
docker build -t fededlv/todo-backend:2.8 .
docker push fededlv/todo-backend:2.8
```

## Deploy in Kubernetes
```
kubectl apply -f manifests/namespace.yaml
kubectl create secret generic todo-db-secret -n project --from-literal=POSTGRES_PASSWORD=<password>
kubectl apply -f manifests/
kubectl apply -f ../todo-app/manifests/
curl http://localhost:8081/todos
```

## Clean up
```
kubectl delete deployment/todo-backend-dep statefulset/todo-db-stset -n project
kubectl delete service/todo-backend-svc service/todo-db-svc -n project
kubectl delete configmap/todo-backend-config configmap/todo-db-config secret/todo-db-secret -n project
# Borra los datos:
kubectl delete pvc todo-db-data-todo-db-stset-0 -n project
kubectl delete cronjob/wikipedia-todo-cronjob -n project
```