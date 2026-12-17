# Каналы уведомлений: Telegram и Mattermost

Статус: **подготовка, код не изменён**. Документ фиксирует целевую схему,
чтобы реализация не потребовала переделки настроек, хранилища и планировщика.
Отправка по-прежнему идёт только по e-mail.

## 1. Что уже есть в проекте

Опираемся на существующие поля и настройки, чтобы не дублировать данные:

- `users.telegram_username` — никнейм Telegram сотрудника (без `@`);
- `users.mattermost_username` — никнейм Mattermost;
- `employees.mattermost_username` — никнейм в справочнике;
- `config.integrations.mattermost_base_url` — базовый URL Mattermost; пока
  используется только для показа поля никнейма (`MattermostEnabled`);
- `company_settings` — SMTP, лимит импорта и расписание дайджестов;
- `users.calendar_digest_birthdays/holidays/vacations` — подписки на слои
  дайджеста (канал пока один — e-mail).

Не хватает трёх вещей:

1. адресов доставки для Telegram (бот не может писать по `@username`, пока
   пользователь не начал диалог — нужен `chat_id`);
2. корпоративных настроек каналов (URL прокси, вебхук Mattermost, секреты);
3. журнала исходящих уведомлений с ретраями, чтобы не терять сообщения и
   видеть ошибки доставки.

## 2. Целевая архитектура

```
планировщик / рассылка
        │
        ▼
 NotificationService (выбор получателей и каналов)
        │
        ├── EmailSender     → SMTP (уже есть)
        ├── TelegramSender  → HTTPS → PHP webhook-прокси → Telegram Bot API
        └── MattermostSender→ HTTPS → incoming webhook или Bot API
        │
        ▼
 notification_outbox (журнал, ретраи, статусы)
```

Отправка становится асинхронной: сервис только раскладывает сообщения в
очередь, а фоновый воркер (один на приложение, как `DigestScheduler`) делает
HTTP-вызовы. Это важно для Telegram и Mattermost: внешний сервис может
отвечать медленно или быть недоступен, и это не должно задерживать HTTP-запросы
пользователя и следующий проход планировщика.

## 3. Модель данных (предложение)

### 3.1. Настройки компании

Добавить в `company_settings` (отдельная миграция, например `000036`):

| Поле | Назначение |
| --- | --- |
| `telegram_enabled` | канал включён |
| `telegram_proxy_url` | базовый URL PHP-прокси, только HTTPS |
| `telegram_proxy_secret_enc` | секрет подписи запросов, шифруется `SecretBox` |
| `mattermost_enabled` | канал включён |
| `mattermost_webhook_url` | incoming webhook для сообщений в канал |
| `mattermost_bot_token_enc` | токен бота, если нужны личные сообщения |
| `notification_retry_limit` | число попыток, по умолчанию 3 |

Секреты хранить только в зашифрованном виде, как `smtp_password_enc`; в UI
показывать признак «сохранён» и кнопку очистки, а не само значение.

### 3.2. Адреса доставки пользователя

```sql
CREATE TABLE user_notification_addresses (
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    channel    TEXT NOT NULL CHECK (channel IN ('telegram', 'mattermost')),
    address    TEXT NOT NULL,          -- chat_id для Telegram, user_id для Mattermost
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (user_id, channel)
);
```

Для Telegram `address` — числовой `chat_id`, который присылает прокси после
того, как сотрудник нажал `/start`. `users.telegram_username` остаётся
подсказкой для прокси и для отображения в профиле.

### 3.3. Журнал отправки

```sql
CREATE TABLE notification_outbox (
    id           INTEGER PRIMARY KEY,
    company_id   INTEGER NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    user_id      INTEGER REFERENCES users(id) ON DELETE SET NULL,
    channel      TEXT NOT NULL CHECK (channel IN ('email', 'telegram', 'mattermost')),
    layer        TEXT NOT NULL,        -- birthdays, holidays, vacations, mailing
    recipient    TEXT NOT NULL,
    subject      TEXT NOT NULL DEFAULT '',
    body_text    TEXT NOT NULL DEFAULT '',
    body_html    TEXT NOT NULL DEFAULT '',
    dedupe_key   TEXT NOT NULL UNIQUE, -- company+layer+date+user+channel
    status       TEXT NOT NULL DEFAULT 'pending'
                 CHECK (status IN ('pending', 'sending', 'sent', 'failed', 'skipped')),
    attempts     INTEGER NOT NULL DEFAULT 0,
    last_error   TEXT NOT NULL DEFAULT '',
    scheduled_at TEXT NOT NULL,
    sent_at      TEXT,
    created_at   TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
```

`dedupe_key` защищает от повторной отправки при рестарте и от гонки между
проходами планировщика. Для e-mail журнал можно включить позже, не меняя
схему.

## 4. Telegram через webhook-прокси

Приложение **не хранит токен бота** и не обращается к `api.telegram.org`
напрямую. Все обращения идут на PHP-прокси по HTTPS.

### 4.1. Зачем прокси

- токен бота и его ротация остаются на стороне прокси;
- прокси решает проблему «бот не может писать по username»: хранит
  соответствие `telegram_username`/`chat_id` и обновляет его по `/start`;
- можно ограничить исходящие IP, включить очередь и ретраи Telegram API;
- проще обойти сетевые ограничения на стороне сервера приложения.

### 4.2. Черновик контракта

`POST {telegram_proxy_url}/send`

Заголовки:

```
Content-Type: application/json
X-Workspace-Timestamp: 1760000000
X-Workspace-Signature: hex(HMAC-SHA256(secret, timestamp + "." + raw_body))
```

Тело:

```json
{
  "company_id": 1,
  "recipient": {
    "chat_id": "123456789",
    "username": "ivanpetrov"
  },
  "message": {
    "text": "Сегодня день рождения: Петров И.",
    "parse_mode": "HTML",
    "disable_web_page_preview": true
  },
  "dedupe_key": "1:birthdays:2026-12-15:42:telegram"
}
```

Ответ `200`:

```json
{"ok": true, "message_id": 987654, "chat_id": "123456789"}
```

Ответ `4xx/5xx`:

```json
{"ok": false, "error": "chat not found", "retryable": false}
```

Правила:

- `retryable=false` — сообщение помечается `failed` и не повторяется
  (например, пользователь заблокировал бота);
- `retryable=true` или сетевой таймаут — попытка повторяется с backoff
  (1, 5, 15 минут), но не больше `notification_retry_limit`;
- прокси обязан проверять подпись и отклонять запросы старше 5 минут;
- прокси возвращает `chat_id`, чтобы приложение могло сохранить его в
  `user_notification_addresses`.

### 4.3. Привязка сотрудника

1. В профиле сотрудника рядом с ником Telegram показывается кнопка
   «Подключить Telegram».
2. Приложение генерирует одноразовый токен привязки и ссылку
   `https://t.me/<bot>?start=<token>`.
3. Сотрудник открывает ссылку, прокси получает `/start <token>`, проверяет токен
   у приложения (или в своей БД) и сохраняет `chat_id`.
4. Прокси вызывает `POST {app}/integrations/telegram/link` с `chat_id` и
   подписью; приложение записывает адрес и показывает статус «подключено».

Если обратный вызов приложению нежелателен, можно оставить привязку целиком
на стороне прокси: приложение отправляет `username`, прокси сам находит
`chat_id`. Тогда таблица `user_notification_addresses` для Telegram не нужна,
но появляется зависимость от полноты базы прокси — это нужно подтвердить по
PHP-реализации.

## 5. Mattermost

Два режима, выбрать при внедрении:

1. **Incoming webhook (проще).** Сообщения идут в канал, а не в личку.
   Подходит для общих дайджестов «дни рождения компании». URL вебхука —
   корпоративная настройка, секрет не нужен, но URL сам по себе секретный.
2. **Bot API (личные сообщения).** Нужны базовый URL Mattermost и токен бота;
   получатель определяется по `mattermost_username`. Требует HTTPS и прав
   бота на создание личных каналов.

Рекомендуемый порядок: сначала вебхук для общих событий, затем бот для личных
дайджестов. Пока в проекте есть только `mattermost_base_url`; вебхук и токен
добавляются в `company_settings` из раздела 3.1.

## 6. Выбор каналов пользователем

Текущие флаги `calendar_digest_*` означают «получать слой». Канал предлагается
добавить отдельной таблицей, чтобы не плодить булевы колонки:

```sql
CREATE TABLE user_notification_channels (
    user_id  INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    layer    TEXT NOT NULL CHECK (layer IN ('birthdays', 'holidays', 'vacations', 'mailing')),
    channel  TEXT NOT NULL CHECK (channel IN ('email', 'telegram', 'mattermost')),
    enabled  INTEGER NOT NULL DEFAULT 1,
    PRIMARY KEY (user_id, layer, channel)
);
```

Правило: если для слоя нет ни одной включённой записи, используется e-mail
(обратная совместимость). В UI личных настроек появляются чекбоксы каналов
рядом с существующими подписками.

## 7. Изменения в коде при внедрении (не сейчас)

1. `internal/service/notifications.go` — интерфейс канала, диспетчер, политика
   выбора каналов.
2. `internal/service/telegram.go`, `internal/service/mattermost.go` —
   HTTP-клиенты с таймаутами, подписью и разбором ответов.
3. `internal/service/notification_worker.go` — воркер очереди по образцу
   `DigestScheduler` (горутина, тикер, `Stop`).
4. `DigestScheduler` перестаёт вызывать SMTP напрямую: строит сообщение и
   передаёт его диспетчеру.
5. `MailingService` получает те же каналы; e-mail остаётся обязательным.
6. Настройки компании: блоки «Telegram» и «Mattermost» на странице
   организации, секреты — через `SecretBox`.
7. Личные настройки: каналы по слоям и статус привязки Telegram.
8. Аудит: `notification.sent`, `notification.failed`, `channel.updated` в
   `audit_logs`.

## 8. Безопасность

- только HTTPS для прокси и Mattermost;
- HMAC-подпись с меткой времени и окном 5 минут, сравнение за постоянное время;
- секреты шифруются существующим `SecretBox` и никогда не отдаются в шаблон;
- ограничение размера тела и числа получателей на запрос;
- журнал не хранит токены и пароли, только адрес получателя и текст;
- ошибки внешних сервисов обрезаются перед записью в лог (как в
  `organizationMailTest`);
- для прокси — allowlist IP приложения и отдельный лимит запросов.

## 9. План внедрения

| Этап | Результат | Зависимости |
| --- | --- | --- |
| 1 | Миграция `000036`: настройки каналов, адреса, outbox | согласование схемы |
| 2 | Интерфейс `Channel`, диспетчер, воркер, журнал | этап 1 |
| 3 | Mattermost incoming webhook + тестовая отправка | URL вебхука |
| 4 | Telegram-прокси по контракту из раздела 4 | PHP-реализация и токен бота |
| 5 | Каналы в личных настройках и UI компании | этапы 2–4 |
| 6 | Перевод дайджеста и рассылок на диспетчер | этап 5 |

## 10. Что нужно подтвердить по PHP-реализации

- точный URL и метод (`POST /send` или иной);
- способ аутентификации: HMAC, статический Bearer или оба;
- где хранится соответствие `username → chat_id` и кто инициирует привязку;
- формат ответа и признак `retryable`;
- поддержка `parse_mode`, длины сообщения и разбиения на части;
- есть ли обратный вызов приложению при `/start`;
- ограничения по частоте и белый список IP.

До подтверждения контракта реализацию Telegram не начинаем: сейчас достаточно
согласованной схемы данных и понимания, что приложение общается только с
прокси.
