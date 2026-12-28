# Каналы уведомлений: Telegram и Mattermost

Статус: **Mattermost Bot API, Telegram через webhook-прокси и правила дайджестов
реализованы; журнал outbox — в подготовке**. Документ фиксирует целевую схему,
чтобы дальнейшая реализация не потребовала переделки настроек, хранилища и планировщика.
Сейчас дайджесты дней рождения и отпусков уходят по e-mail и, если настроено,
в личные сообщения Mattermost и Telegram.

## 1. Что уже есть в проекте

Опираемся на существующие поля и настройки, чтобы не дублировать данные:

- `users.telegram_username` — никнейм Telegram сотрудника (без `@`);
- `users.mattermost_username` и `employees.mattermost_username` — никнейм
  Mattermost в профиле и справочнике;
- `company_settings` — SMTP, лимит импорта, расписание дайджестов, правила
  уведомлений (`birthday_advance_*`, `vacation_reminder_*`) и настройки
  Mattermost (`mattermost_url`, `mattermost_token_enc`);
- `config.integrations.mattermost_base_url` — устаревшая глобальная настройка:
  видимость поля и ссылок Mattermost теперь определяется настройками
  организации;
- `users.calendar_digest_birthdays/holidays/vacations` — подписки на слои
  дайджеста (e-mail и личные сообщения Mattermost).

Не хватает трёх вещей:

1. адресов доставки для Telegram (бот не может писать по `@username`, пока
   пользователь не начал диалог — нужен `chat_id`);
2. корпоративных настроек остальных каналов (Telegram, входящий вебхук
   Mattermost для общих каналов, секрет прокси);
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

Для Mattermost и правил дайджестов поля уже добавлены в `company_settings`
миграцией `000042_notification_rules_and_mattermost`:

| Поле | Назначение |
| --- | --- |
| `mattermost_url` | HTTPS-адрес сервера Mattermost организации |
| `mattermost_token_enc` | токен бота, шифруется `SecretBox` |
| `birthday_advance_enabled` | предупреждать о днях рождения заранее |
| `birthday_advance_days` | за сколько дней (1–30, по умолчанию 1) |
| `birthday_advance_every_day` | в окне предупреждения отправлять ежедневно, а не один раз |
| `vacation_reminder_days` | за сколько дней напоминать об отпуске (0–30, `0` отключает) |
| `vacation_reminder_every_day` | напоминать ежедневно, а не один раз |
| `last_vacation_digest_date` | дата последнего отпускного дайджеста компании |

Целевая схема остальных каналов (пока не реализовано) — добавить в
`company_settings` (отдельная миграция, например `000036`):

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

Реализована отправка дайджестов в Telegram. Организация задаёт в разделе управления
«Уведомления» (`/management/notifications`, для системного администратора —
`/management/organizations/{id}/notifications`):

- `company_settings.telegram_proxy_url` — полный HTTPS-адрес обработчика
  webhook-прокси (например, `https://site.example/tbot/itsend.php`);
- `company_settings.telegram_token_enc` — токен бота, шифруется `SecretBox`;
  в форме показывается только признак «сохранён» и возможность его удалить.

Если URL прокси не указан, приложение отправляет запрос напрямую в
`https://api.telegram.org/bot<token>/sendMessage`. Если URL указан, используется
контракт PHP-примера `itsend.php` из `c:\1.whook`:

`POST {telegram_proxy_url}?tc={token}`

Заголовок `Content-Type: application/json`, тело:

```json
{
  "chat_id": "123456789",
  "text": "Дни рождения сегодня — ООО «Альфа»\n\nДобрый день, Николай!\n\n...",
  "disable_web_page_preview": true
}
```

Токен передаётся в параметре `tc` (существующие query-параметры URL прокси
сохраняются). Ответ `200` с `{"ok": true, ...}` считается успешным; ответ
`{"ok": false, "description": "..."}` или HTTP-ошибка логируются как ошибка
доставки без прерывания остальных получателей.

Получатель определяется по `users.telegram_chat_id`, при этом учитываются
`users.telegram_registered_at` (подключение завершено) и
`users.calendar_digest_telegram` (сотрудник выбрал Telegram как способ доставки).
Сотрудник подключает бота в разделе «Настройки»: на странице создаётся одноразовый
код регистрации со сроком жизни 10–30 минут (настройка `telegram_code_ttl_minutes`),
показывается ссылка `https://t.me/<telegram_bot_name>?start=<код>` и код. Сотрудник
отправляет код боту; сервер принимает входящие обновления на
`POST /integrations/telegram/webhook` (напрямую от Telegram или через пересылку из
PHP-прокси), сохраняет `chat_id`, удаляет использованный код, включает способ
доставки Telegram и отправляет подтверждение.

Для сайтов, работающих только на отправку и недоступных для входящего webhook,
предусмотрен ручной ввод chat ID в том же блоке «Telegram»: сотрудник указывает
числовой ID личного чата и сохраняет настройки. Сервер сохраняет
`users.telegram_chat_id`, отметку `telegram_registered_at`, удаляет ожидающий код и
включает `calendar_digest_telegram`. После сохранения chat ID не показывается:
вместо него отображаются отмеченный чекбокс «Бот уведомлений подключён» и пустое
поле «Изменить chat ID» (можно ввести новое значение) либо снять чекбокс
«Бот уведомлений подключён» и сохранить настройки, чтобы удалить привязку.
Снятие чекбокса очищает `telegram_chat_id` и `telegram_registered_at`, выключает
`calendar_digest_telegram` и удаляет ожидающий код; при следующем открытии страницы
создаётся новая ссылка с новым кодом. Старые chat ID без отметки
`telegram_registered_at` не считаются подключённым ботом и не используются для
рассылок.

Дайджесты получают активные подписчики слоя «Дни рождения» или «Отпуска», у которых
включён способ доставки Telegram и бот подключён. Подробная инструкция —
в [11-telegram-bot-registration.md](11-telegram-bot-registration.md).

## 5. Mattermost

Реализован режим **Bot API (личные сообщения)**. Организация задаёт HTTPS URL
сервера и токен бота в разделе управления «Уведомления»
(`/management/notifications`, для системного администратора —
`/management/organizations/{id}/notifications`). Токен хранится зашифрованным, в
форме показывается только признак «сохранён» и возможность его удалить.

Планировщик дайджестов отправляет личные сообщения подписчикам слоя
«Дни рождения» или «Отпуска», у которых в справочнике заполнен никнейм
Mattermost:

1. `GET /api/v4/users/me` — проверка токена и получение id бота;
2. `GET /api/v4/users/username/{username}` — поиск сотрудника по никнейму;
3. `POST /api/v4/channels/direct` — открытие личного канала с сотрудником;
4. `POST /api/v4/posts` — отправка сообщения.

Все запросы идут с заголовком `Authorization: Bearer <token>`. Если URL
организации не задан, поля никнейма Mattermost в профиле и административных
формах скрыты, а ссылки Mattermost не показываются в справочнике и карточках
сотрудников. Глобальная настройка `config.integrations.mattermost_base_url`
больше не включает этот функционал.

Режим **incoming webhook** для общих каналов пока не реализован и остаётся
возможным следующим шагом. Пошаговая инструкция по созданию бота на сервере
Mattermost, настройке прав, URL и проверке связки —
в [10-mattermost-setup.md](10-mattermost-setup.md).

## 6. Выбор каналов пользователем

Подписки на слои и выбор способа доставки разделены:

- `users.calendar_digest_birthdays`, `calendar_digest_holidays`,
  `calendar_digest_vacations` — какие слои сотрудник хочет получать (по
  умолчанию выключены);
- `users.calendar_digest_email`, `calendar_digest_telegram`,
  `calendar_digest_mattermost` — способы доставки. По умолчанию для новых
  пользователей все способы выключены; Telegram может включиться после
  подключения бота. При миграции старых баз автоматические значения почты и
  Mattermost сбрасываются в 0, если у пользователя не был включён ни один слой
  рассылки.

В разделе «Настройки» (`/settings`) рядом с подписками на слои расположен блок
**«Куда отправлять рассылку»** с чекбоксами **Почта**, **Telegram** и
**Mattermost**. Справа от рассылок календаря во второй колонке расположен блок
**«Уведомления о дежурствах»**: «За сутки до дежурства», «За час до дежурства»
и «Каждый день о дежурствах на следующий день». Все три флага по умолчанию
выключены; уведомления о дежурствах отправляются по тем же выбранным способам
доставки. Напоминания о своём дежурстве получает назначенный сотрудник;
ежедневную сводку на следующий день получают дежурные подразделения
(пользователи с назначенными дежурствами в нём) и руководители этого
подразделения и родительских подразделений, включая дочерние. Повторная
отправка исключена таблицей `duty_notification_deliveries`. Почта доступна всегда. Telegram доступен, когда в организации
настроен бот и сотрудник подключил его (по коду или вручную по chat ID);
Mattermost — когда организация настроила URL и токен Mattermost, а в профиле
сотрудника указан никнейм Mattermost. Недоступные способы показываются
неактивными чекбоксами с подсказкой, что нужно сделать для их включения;
сервер игнорирует значения недоступных способов из формы и сохраняет прежнюю
настройку сотрудника. При отключении Telegram-бота способ доставки Telegram
выключается.

Запросы получателей дайджестов учитывают выбранные способы: письма получают
подписчики слоя с `calendar_digest_email = 1`; Telegram — с
`calendar_digest_telegram = 1`, заполненным `telegram_chat_id` и отметкой
`telegram_registered_at`; Mattermost — с `calendar_digest_mattermost = 1` и
заполненным никнеймом в справочнике. Отдельная таблица каналов по слоям пока не
нужна; если понадобится выбирать способ доставки для каждого слоя отдельно,
можно добавить таблицу `user_notification_channels` со связкой
`(user_id, layer, channel)`.

## 7. Изменения в коде

Для Mattermost уже реализованы `internal/service/mattermost.go`, настройки
организации в `SettingsService` (`UpdateMattermost`, `MattermostConfig`,
`SendMattermost`), отправка в `DigestScheduler` и скрытие полей/ссылок через
настройки организации. Остальные пункты — план для Telegram, outbox и общих
рассылок:

1. `internal/service/notifications.go` — интерфейс канала, диспетчер, политика
   выбора каналов.
2. `internal/service/telegram.go` — HTTP-клиент прокси с подписью и разбором
   ответов (Mattermost-клиент уже есть).
3. `internal/service/notification_worker.go` — воркер очереди по образцу
   `DigestScheduler` (горутина, тикер, `Stop`).
4. `DigestScheduler` переходит на общий диспетчер и outbox; сейчас он сам
   отправляет e-mail и вызывает `SendMattermost`.
5. `MailingService` получает те же каналы; e-mail остаётся обязательным.
6. Настройки компании: блок «Telegram» и входящий вебхук Mattermost (блок
   «Mattermost» с URL и токеном бота уже есть), секреты — через `SecretBox`.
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

Для Mattermost Bot API уже сделаны настройки компании, шифрование токена,
доставка личных сообщений в дайджестах и скрытие полей до настройки
организации. Журнал outbox, повторные попытки, входящий вебхук и Telegram
остаются в плане.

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
