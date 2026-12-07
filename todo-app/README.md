# Todo app

Servidor HTTP en Go que sirve una página HTML en `/` y una imagen aleatoria de
[Lorem Picsum](https://picsum.photos) en `/image`.

La página tiene un input para nuevos todos (máximo 140 caracteres, validado en el
navegador) y la lista de todos. Los todos **no** los guarda este servicio: el JavaScript
de la página llama a `GET /todos` y `POST /todos`, y el Ingress manda esos pedidos al
servicio [todo-backend](../todo-backend).

```
browser ──GET html / js / image──▶ Ingress "/"       ──▶ todo-app-svc     ──▶ todo-app
browser ──GET/POST /todos────────▶ Ingress "/todos"  ──▶ todo-backend-svc ──▶ todo-backend
```

| Variable    | Default                       | Uso                                  |
|-------------|-------------------------------|--------------------------------------|
| `PORT`      | `8080`                        | Puerto HTTP                          |
| `IMAGE_DIR` | `./files`                     | Carpeta donde se cachea la imagen    |
| `IMAGE_TTL` | `10m`                         | Vigencia de la imagen (ej. `30s`)    |
| `IMAGE_URL` | `https://picsum.photos/1200`  | Origen de la imagen                  |

`POST /shutdown` termina el proceso (solo para probar que la imagen persiste tras un crash).

## Run locally
```
PORT=3000 go run .
```
Sin Ingress, `/todos` no llega al backend: la lista sale vacía con "Could not load todos".

## Image
```
docker build -t fededlv/todo-app:2.2 .
docker push fededlv/todo-app:2.2
```

## Deploy in Kubernetes
```
kubectl apply -f manifests/namespace.yaml
kubectl apply -f manifests/
kubectl get pods -n project
kubectl logs -f deployment/todo-app-dep -n project
```

## Test with port-forward
```
kubectl port-forward -n project deployment/todo-app-dep 3003:3000
```
Abrir http://localhost:3003 en el navegador.

## Update
Con el cluster ya creado, alcanza con cambiar el tag de la imagen y aplicar:
```
kubectl apply -f manifests/
kubectl rollout status deployment/todo-app-dep
```

Aplicar los manifiestos (PV + PVC + Deployment + Service ClusterIP + Ingress) junto con el backend:
```
kubectl apply -f ../todo-backend/manifests/
kubectl apply -f manifests/
kubectl get pv,pvc,pods,svc,ing
```

Abrir http://localhost:8081 en el navegador.

## Probar la persistencia
```
curl -X POST http://localhost:8081/shutdown   # o: kubectl delete pod -l app=todo-app
kubectl get pods -w                           # RESTARTS sube / pod nuevo
```
Recargar la página: la imagen tiene que ser la misma.
```
docker exec k3d-k3s-default-agent-0 ls -l /tmp/kube-todo
```

## Clean up
```
kubectl delete -f manifests/
kubectl delete -f ../todo-backend/manifests/
```
Un PV en estado `Released` no se vuelve a vincular solo: borrarlo y crearlo de nuevo.