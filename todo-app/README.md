# Todo app

Servidor HTTP en Go que sirve una página HTML en `/` y una imagen aleatoria de
[Lorem Picsum](https://picsum.photos) en `/image`.

La imagen se guarda en `IMAGE_DIR` (un PersistentVolume en Kubernetes) y se mantiene
durante 10 minutos. Cuando vence, se sirve la vieja una vez más mientras se descarga
la nueva en segundo plano; la siguiente request ya recibe la nueva. La edad se toma del
`mtime` del archivo, así que sobrevive a reinicios del contenedor.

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

## Image
```
docker build -t fededlv/todo-app:1.12 .
docker push fededlv/todo-app:1.12
```

## Deploy in Kubernetes (k3d)
Cluster con el puerto 80 del load balancer expuesto:
```
k3d cluster create --port 8081:80@loadbalancer --agents 2
```

Crear la carpeta del PersistentVolume en el nodo:
```
docker exec k3d-k3s-default-agent-0 mkdir -p /tmp/kube-todo
```

Aplicar los manifiestos (PV + PVC + Deployment + Service ClusterIP + Ingress):
```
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
```
Un PV en estado `Released` no se vuelve a vincular solo: borrarlo y crearlo de nuevo.