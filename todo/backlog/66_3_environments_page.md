# 66, часть 3: страница Environments в режиме Project
Status: ready-for-agent
Priority: 1
Parent: 66_ui_devices_environments_tokens
Part: 3/3
Blocked by: 66_2_devices_page
Closes parent: yes

Спецификация — `todo/backlog/66_ui_devices_environments_tokens.md`, решения 1, 5, 7–9. Образец страницы — страница Tags и страница Devices из части 2; правила режима — ADR 0027 с поправкой от 2026-12-04.

## Панель и экран

- Новое значение `projectScreen` и кнопка `Environments` в панели после `Devices`, перед слотом Scenes. Иконка — новая, в стиле набора `uiutil/icons.go`.
- Кнопка горит, пока страница показана; нажатие на показанной странице возвращает к сценам. `ScreenShown()` отдаёт `("Environments", "the scenes")`; строка навигации — `Project · Main · Environments`.
- Открытие страницы читает Environments и Devices: строки пар показывают имена Device. Стрелка «назад» на телефоне закрывает карточку к списку («Back to the environments»).

## Список

- Отсортирован по имени без учёта регистра; ручки перетаскивания нет.
- Строка: имя и комментарий. Пустой список: «No environments yet: create one to get started.»
- «+» открывает форму создания: Name, Comment, Create и Cancel. Create отправляет `POST …/environments` с телом `{name, comment, version}` и Version Draft; после 201 созданный Environment выбран. Отказы — как у Device: 409 «Environment name is already taken in the project» под именем, 409 `draft_conflict` по общему правилу.

## Карточка Environment

- Имя и комментарий редактируются на месте: blur, Enter (`Ctrl`/`Cmd+Enter` для комментария) или галочка отправляют одно `PUT …/environments/{id}` с Version Draft; неизменённое поле ничего не отправляет.
- Ниже идут блок «Devices in this Environment» и удаление.

## Devices in this Environment

- Пары выбранного Environment читаются `GET …/environments/{id}/devices` при его выборе и перечитываются по событиям — как Widgets выбранной Scene (`uiutil.LoadFor`): ответ для другого Environment отбрасывается, и чтение повторяется.
- Строка пары: имя Device (по `device_id` из списка Devices; сам ID, если списка ещё нет) и его протокол.
- Параметры — JSON только для чтения; карандаш открывает текстовое поле, blur отправляет `PUT …/environments/{id}/devices/{device_id}` с телом `{params, version}` и Version Draft (200). Текст уходит на сервер как есть, без разбора на клиенте: невалидный JSON отвергает сервер (400), сообщение показывается под полем, текст сохраняется. Esc и крест возвращают текст сервера.
- Корзина пары — модальное окно «да/нет» (пара — строка страницы, ADR 0027) — `DELETE …/environments/{id}/devices/{device_id}?version=V`.
- «+» открывает строку с выбором Device из числа тех, которых в этом Environment ещё нет; галочка отправляет `PUT …/environments/{id}/devices/{device_id}` с `{params: {}, version}` (201), крест закрывает строку без запроса. Когда свободных Device нет, «+» выключен.

## Удаление Environment

- Опасный блок под линией: корзина и модальное окно, требующее ввести имя Environment точно.
- Пояснение: Environment, в котором стоят Device, не удаляется — сначала уберите его пары; и сколько пар он держит.
- Confirm отправляет `DELETE …/environments/{id}?version=V`. После 200 выбор сброшен, список перечитан. 409 «Environment still holds devices…» — сообщение сервера в окне, окно остаётся открытым. 409 `draft_conflict` — по общему правилу, окно открыто.

## События

- `eventlog.ReloadTargetsFor`: `environment_*` — флаг `Environments`; `environment_device_*` — ключ затронутого Environment (событие несёт `environment_id`). Оба — записи содержимого, поэтому `DraftChanged()` их учитывает: Undo и Redo и отметка несохранённых изменений следуют за событиями. `projectTargets` на `EventProjectResync` включает Environments и пары выбранного Environment.
- Режим: флаг `Environments` перечитывает список; ключ Environment, равный выбранному, перечитывает его пары (неизвестный ключ — пары всех показанных); `device_*` уже перечитывает Devices, и строки пар берут имена из нового списка.
- Комментарий «The Project mode shows no Environments yet (task 66)» из `reload.go` уходит.

## Тесты

- Список по имени, выбор, переименование на месте, создание и его отказы.
- Пары: загрузка для выбранного Environment и сброс ответа чужого; добавление с `params: {}`; правка параметров по blur и отказ 400 с сохранённым текстом; удаление пары.
- Удаление Environment: окно называет число пар; 409 оставляет окно открытым.
- События: `environment_created` перечитывает список; `environment_device_updated` перечитывает пары названного Environment; оба поднимают `DraftChanged()`; `device_updated` меняет имя в строке пары.
- Телефон: список и карточка по одной панели.

## Проверка

- `make build`, `make test`, `make bruno_test`.
- Браузер (правило 9 `AGENTS.md`) на сидe: `bench` держит `sim` с параметрами `{"address":"127.0.0.1:1502"}`, `lab` — `gateway` с `{"address":"127.0.0.1:1503"}`. Добавить `sim-2` в `lab`, отредактировать параметры, убрать пару; попробовать удалить `bench` — окно называет одну пару, сервер отказывает; удалить Environment без пар. Консоль без ошибок.
- Сквозной сценарий: создать Tag и Device со строкой конфигурации на этот Tag, назначить Device поставщиком Tag'а на странице Tags, создать Environment с парой, выпустить токен, сохранить состояние и задеплоить его. Запустить симулятор с этим токеном и именем Environment (`--token`, `--config` с копией `tests/device_simulator/example.yaml`) — значения Tag'а приходят в Operation.
- После проверки сервер остаётся запущенным на `http://localhost:8080` (правило 13 `AGENTS.md`).

## Вне объёма

- Типизированная форма параметров связи.
- Персональный порядок списка.
- Хвосты задачи 70.

## Связанное

- Родитель: `todo/backlog/66_ui_devices_environments_tokens.md`.
- Части 1 и 2 — операции клиента и страница Devices.
- `internal/server/interface/ui/eventlog/reload.go`, `internal/server/interface/ui/project/`.
- ADR 0027 (поправка от 2026-12-04), ADR 0016, ADR 0022, ADR 0008.
