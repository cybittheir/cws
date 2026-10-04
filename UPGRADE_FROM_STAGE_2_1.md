# Обновление с Stage 2.1 до Stage 2.2.1

## Назначение

Stage 2.2.1 стабилизирует SQLite-версию Этапа 2. Обновление не требует удаления
`data/corporate-workspace.db` и не пересоздаёт существующих пользователей, профили,
сессии или журналы аудита.

## Что изменено

- Добавлен журнал встроенных SQLite-миграций `schema_migrations`.
- Добавлена миграция `000002_stage_2_2_1.sql` с индексами.
- Смена активной компании теперь выполняется только `POST /switch-company`.
- Истёкшие сессии очищаются при запуске и после успешного входа.
- Время жизни cookie и серверной сессии использует единый параметр
  `security.session_ttl_seconds` со значением по умолчанию 28800 секунд.
- Обновление контактов проверяет активную компанию и версию записи.
- Личный email скрыт в справочнике, если пользователь отключил его показ.
- Обновлены формы и сообщения профиля.

## Перед обновлением

```bash
git status
git branch stage-2-2-before-stage-2-2-1
cp data/corporate-workspace.db backups/corporate-workspace-before-stage-2-2-1.db
```

В PowerShell:

```powershell
Copy-Item .\data\corporate-workspace.db .\backups\corporate-workspace-before-stage-2-2-1.db
```

## Проверка

```bash
go fmt ./...
go test ./...
go vet ./...
go build ./cmd/server
go run ./cmd/server
```

Проверьте `/healthz`, вход, POST-переключение компании, выход и редактирование профиля.

## Откат

Остановите сервер и верните код:

```bash
git reset --hard stage-2-2-before-stage-2-2-1
```

Если необходимо вернуть также SQLite:

```bash
cp backups/corporate-workspace-before-stage-2-2-1.db data/corporate-workspace.db
```
