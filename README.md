# Corporate Workspace — Stage 2.2.1

Stage 2.2.1 is a compatible stabilization update for the SQLite-based Stage 2.1 release.
Profiles, server-side sessions, audit data and existing SQLite data survive application
restart and update.

## Quick start

```bash
go mod tidy
go fmt ./...
go run ./cmd/server
```

Open http://localhost:8080.

On the first start, the application creates `data/corporate-workspace.db`, applies
embedded migrations and, when `bootstrap.seed_demo_data` is enabled, creates demo data.

## Demo access

- `admin@alpha.example` / `demo` — access to two companies.
- `ivan@alpha.example` / `demo` — access to one company.

## Stage 2.2.1 highlights

- Embedded migration history in `schema_migrations`.
- Automatic Stage 2.1 to Stage 2.2.1 SQLite upgrade without deleting the database.
- Server-side session cleanup and configurable TTL.
- POST-only active-company switch with membership verification.
- Optimistic locking and audit records for contact changes.
- Personal email visibility respected by the directory.
- Safer login, profile and external-link handling.

## Configuration

`server.address` accepts either a bare IP/hostname or `host:port`. When the port
is omitted, `server.public_port` is used as the listening port (default `8080`).
If the main address is bound to a specific interface, the addresses from
`server.admin_hosts` (hostnames are resolved, `localhost` expands to `127.0.0.1`
and `::1`) are opened as additional listeners on the same port, so the admin
panel stays reachable locally. Failures to bind an additional address are
logged and do not stop the main listener. A wildcard address (`0.0.0.0`, `::`
or an empty host) already covers all interfaces and needs no extra listeners.

```json
"server": {
  "address": "192.168.1.10",
  "public_port": 8080,
  "admin_hosts": ["localhost", "127.0.0.1", "::1"]
}
```

`security.session_ttl_seconds` defaults to `28800` seconds if it is missing from an
existing configuration file. For local HTTP development keep `cookie_secure` set to
`false`; set it to `true` behind HTTPS.

`bootstrap.seed_demo_data` controls whether an empty database receives demo users.
It does not alter a database that already contains users.

## Версионирование и сборка

Версия, номер сборки и дата хранятся в `version.json` и встраиваются в исполняемый файл
при сборке. Информация о версии показывается в подвале рядом с названием проекта и в
`GET /healthz`; доступна команда `server.exe --version`.

```powershell
# обычная сборка с текущей версией из version.json
.\scripts\build.ps1

# увеличить номер сборки на 1, обновить version.json и собрать
.\scripts\build.ps1 -Bump

# явно задать версию и номер сборки
.\scripts\build.ps1 -Version 0.10.0 -Build 285
```

## Favicon

По умолчанию сайт использует встроенный значок: красный фон и белые буквы CW/CWs.
В настройках организации (`/management/organizations/{id}/settings`) в блоке «Favicon сайта»
администратор может загрузить свой ICO или PNG (до 1 МБ) для всего сайта или вернуть
стандартный значок. Значок отдаётся по адресу `/favicon.ico`.

## Календари и дежурства

В настройках организации (`/management/organizations/{id}/settings`, блок «Календари»)
администратор подключает или отключает календари «Корпоративное авто», «Переговорная
комната» и «Дежурства». График дежурств ведётся на странице `/management/duties`
администратором компании, менеджером (роль `hr`) и руководителем подразделения
(в пределах подконтрольных подразделений); все изменения записываются в историю действий
и журнал аудита. Дежурства отображаются в календаре отдельным слоем «Дежурства».

## Уведомления

Настройки почты, Telegram, Mattermost, планировщика рассылок и шаблонов уведомлений
вынесены в отдельный раздел управления «Уведомления» (`/management/notifications`).
Для системного администратора доступна также страница конкретной организации:
`/management/organizations/{id}/notifications`.

## Verification

```bash
go vet ./...
go test ./...
go build ./cmd/server
```

See `UPGRADE_FROM_STAGE_2_1.md` for update and rollback steps.
