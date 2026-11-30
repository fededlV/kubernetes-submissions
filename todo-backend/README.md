# Todo backend

Servicio en Go que guarda los todos del proyecto **en memoria** (se pierden si el pod
se reinicia; más adelante se reemplaza por una base de datos).

| Método | Path     | Body                     | Respuesta                                 |
|--------|----------|--------------------------|-------------------------------------------|
| GET    | `/todos` | —                        | `200` `[{"id":1,"content":"..."}]`        |
| POST   | `/todos` | `{"content":"..."}`      | `201` `{"id":1,"content":"..."}` / `400`  |

`content` tiene que tener entre 1 y 140 caracteres (se valida también en el servidor).
El puerto se toma de `PORT` (por defecto 3000).

```
browser ──GET html / js / image──▶ Ingress "/"       ──▶ todo-app-svc     ──▶ todo-app
browser ──GET/POST /todos────────▶ Ingress "/todos"  ──▶ todo-backend-svc ──▶ todo-backend
```

## Run locally
```
PORT=3001 go run .
curl localhost:3001/todos
curl -X POST -H 'Content-Type: application/json' -d '{"content":"Learn Kubernetes"}' localhost:3001/todos
```

## Image
```
docker build -t fededlv/todo-backend:2.2 .
docker push fededlv/todo-backend:2.2
```

## Deploy in Kubernetes (k3d)
El Ingress está en `todo-app/manifests/ingress.yaml` y manda `/todos` a este servicio.
```
kubectl apply -f manifests/
kubectl apply -f ../todo-app/manifests/
kubectl get pods,svc,ing
curl http://localhost:8081/todos
```

## Clean up
```
kubectl delete -f manifests/
```