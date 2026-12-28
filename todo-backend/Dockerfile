FROM golang:1.22-alpine AS build
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
RUN CGO_ENABLED=0 go build -o todo-backend .

FROM scratch
COPY --from=build /app/todo-backend /todo-backend
EXPOSE 3000
ENTRYPOINT [ "/todo-backend" ]