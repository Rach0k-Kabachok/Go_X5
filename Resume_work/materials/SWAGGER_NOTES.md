# Swagger

Файлы в `../order-service/docs/` — `docs.go`, `swagger.json` и `swagger.yaml` —
генерируются командой `make swagger` из папки `Resume_work/order-service`.
Пути ниже относительно папки сервиса. Аннотации: `cmd/api/main.go`, `internal/handler/*.go`, `internal/auth/auth.go`.
Файлы хранятся вместе с кодом; генератор закреплён в Makefile.

UI: `/swagger/index.html`, спецификация: `/swagger/doc.json`.
Получите токен через `POST /auth/token`, нажмите Authorize и введите `Bearer <токен>`.
Health и документация открыты. Все `/api/v1/*` требуют JWT, запись — scope `write`.
