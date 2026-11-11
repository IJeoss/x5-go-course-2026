# Swagger

api-документация генерируется через swaggo

генерация:

```bash
go run github.com/swaggo/swag/cmd/swag@v1.16.6 init -g cmd/api/main.go -o docs --parseInternal
```

результат:
- `docs.go`
- `swagger.json`
- `swagger.yaml`

после запуска сервера swagger доступен по адресу:

`http://localhost:8080/swagger/index.html`

json-спецификация:

`http://localhost:8080/swagger/doc.json`
