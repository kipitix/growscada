# growctl: манифесты Device и Environment

Status: ready-for-agent
Priority: 3

Слой C. Термины — `GLOSSARY.md` (Device, Environment, Environment Device, Supplier). Архитектурное решение о естественных ключах и явных ссылках — `docs/adr/0028-growctl-manifests-name-project-content-by-natural-key.md`.

REST для Device, Environment, Environment Device и полного определения Tag уже есть (задачи 34_4, 68/102, 69). Эта задача не меняет сервер: она добавляет контракт манифестов, планировщик и команды growctl.

## Контракт `contract/manifest/v0`

- Поднять `SchemaVersion()` с 0.5 до **0.6**, выполнить `make schemas` (ADR 0005, правило 4 AGENTS.md). В `TestSchemaIsCommitted` корнями схемы становятся все документы контракта: Tag, Project, Library, WidgetType, Device и Environment — сейчас в схеме манифеста есть только Tag и Project.
- Новые kind'ы: `KindDevice = "Device"`, `KindEnvironment = "Environment"`.
- **Device**:
  ```yaml
  apiVersion: growscada/v0.6
  kind: Device
  metadata:
    name: sim
    project: Main
  spec:
    comment: Симулятор
    protocol: simulation
    config:
      tags:
        - tag: device.speed
          interval: 500ms
          pattern:
            kind: sine
            offset: 1500
            amplitude: 300
            period: 20s
  ```
  `protocol` обязателен. `comment` и `config` можно опустить: это `""` и `{}`, в том числе при обновлении. `config` — YAML-объект в JSON-форме протокола, не строка с JSON. Device Token и параметры связи в Device не входят: токен — секрет, параметры — у Environment Device.
- **Environment**:
  ```yaml
  apiVersion: growscada/v0.6
  kind: Environment
  metadata:
    name: bench
    project: Main
  spec:
    comment: Тестовый стенд
    devices:
      sim:
        params: {}
  ```
  `comment` опускается как `""` и при обновлении очищается. Отсутствующий `spec.devices` не управляет парами; присутствующая карта создаёт/обновляет перечисленные пары, а неперечисленные удаляются только с `--prune`. `devices: {}` без `--prune` ничего не удаляет, с `--prune` отвязывает все Device этого Environment. Ключ карты — имя Device; значение — объект с обязательным `params` (допускается `{}`). Отдельного kind EnvironmentDevice нет.
- **Tag** получает поля полного определения:
  - `spec.description` — трёхпозиционное: ключ отсутствует — описание существующего Tag не меняется (у нового его нет), пустая строка — очистить, непустое значение — задать/обновить;
  - `spec.supplier` — трёхпозиционное: ключ отсутствует — поставщик существующего Tag не меняется (у нового его нет), имя Device — назначить/сменить, `null` — снять поставщика; пустой строки и служебного `people` нет;
  - `spec.type` остаётся обязательным и теперь управляет TagType существующего Tag.
- Парсер обязан отличать отсутствующее поле от явного `null`/пустой строки. Разбор остаётся строгим: неизвестные поля, kind'ы и apiVersion — ошибка; дубликаты имён Device/Environment и дубликаты ключей карт — ошибка.
- `requireAPIVersion`: kind'ы Device/Environment и новые поля Tag появились в **0.6**. Манифест `v0.5` с новыми kind'ами или полями — ошибка с предложением поднять apiVersion; старые манифесты остаются рабочими и не меняют description/supplier существующих Tag'ов.
- growctl валидирует имена `DeviceName`/`EnvironmentName`, `DeviceProtocol` и конфиг `simulation` (`SimulationConfig`, включая совместимость паттерна с TagType) доменными value objects `internal/server/domain/device`, как разрешено engineer-инструментам. Сервисы, репозитории и REST-слои не импортируются. `params` — произвольный JSON-объект: типизация появится вместе с первым сетевым протоколом.

## Привязка к проекту

Device и Environment живут по правилам Tag: опциональный `metadata.project`, иначе `--project`, единственный задекларированный `kind: Project` или контекст. Явное `metadata.project` и `--project` должны совпадать; манифесты разных проектов в одной команде — ошибка. Один `apply` работает в одном проекте, которым может быть и Project, создаваемый этим же планом.

`metadata.name` — натуральный ключ. Переименования через манифест нет: другое имя — другой объект, старый становится кандидатом prune.

## План и предпроверка

План строится до первого изменения и сверяет манифесты с текущим сервером. Все противоречия собираются сразу и выводятся детерминированно по именам:

- `supplier` и ключ `spec.devices` должны указывать на существующий Device или Device из того же манифеста;
- конфиг `simulation` — на существующий Tag или Tag из того же манифеста, с совместимым по TagType паттерном (для Tag из манифеста берётся его желаемый тип);
- для выживающих Device и Tag каждая запись `Device.spec.config.tags` должна в желаемом состоянии иметь поставщиком этот Device (явно или уже на сервере): конфиг называет работу, которую Gateway сможет выполнить; если Device или Tag удаляется этим же планом, несоответствие не мешает;
- ссылка **выживающего** объекта на объект, удаляемый этим же планом, — ошибка. Если удаляются и ссылка, и её цель (например, отсутствующие Tag и Device вместе), план допускает это и удаляет в обратном зависимостям порядке;
- `delete -f` Device дополнительно требует, чтобы все поставляемые Tag и все пары были явно объявлены в том же манифесте; необъявленные ссылки отвергают весь план до изменений;
- `delete -f` Environment удаляет пары, названные в `spec.devices`, и отвергает план до изменений, если у Environment остались необъявленные пары.

Сервер остаётся страховкой от гонок: каждая операция берёт свежий Version Draft. На `409 draft_conflict` `apply` останавливается на первом отказе, печатает выполненные шаги и причину, без автоповторов; повторный запуск идемпотентно доводит план.

## apply

Порядок одного `apply` (существующий порядок Project → Library/WidgetType/Import сохраняется в начале):

1. Tag без supplier — создание и обновление имени нельзя (имя — ключ), description и TagType; существующий supplier сохраняется, пока Device не готов;
2. Device с полным конфигом — его ссылки на Tag уже валидны;
3. supplier у Tag — только когда ключ задан;
4. Environment;
5. пары Environment Device.

Это разрешает цикл «конфиг Device ссылается на Tag, supplier Tag — на Device» без Device с пустым конфигом и без зависимости от того, что у протокола вообще есть допустим пустой конфиг.

- `apply` обновляет существующие Device/Environment и полное определение существующего Tag через `PUT /tags/{id}`. Смена TagType — обычное update-действие без отдельного флага: `diff` показывает её, сервер в той же правке Draft удаляет несовместимые PortBindings, а состояние сбрасывает следующий Deploy.
- `--prune` удаляет отсутствующие объекты **по kind**: манифест с хотя бы одним `kind: Device` прунит прочие Device проекта, с `kind: Environment` — прочие Environment; манифест одного kind другой не трогает. Манифест только Device/Environment не прунит Tag.
- Prune идёт после всех созданий и обновлений, в порядке обратном зависимостям: Tag → пары Environment Device → Environment → Device. Пары исчезающего Environment удаляются все; пары остающегося Environment — те, что не названы в его карте.
- Device, всё ещё заблокированный необъявленной ссылкой, останавливает план с ошибкой сервера — без автоотвязки.
- `--pattern`/`--regex` остаются «зоной ответственности» prune и теперь ограничивают prune Tag, Device и Environment по имени. Обновления и создания фильтр не трогает; пары остающегося Environment прунятся по имени его Device, пары исчезающего Environment уходят вместе с ним.
- Вывод — по строке на выполненный шаг: `kind/name created|updated|unchanged|pruned`; для пары — `environment/<name> device/<name> …`.

## delete

`delete -f` исполняется после плана и предпроверки в порядке:

1. Tag, задекларированные в манифесте;
2. пары, названные в `spec.devices` задекларированных Environment;
3. Environment;
4. Device;
5. Project/Library (существующее поведение).

Отсутствующие объекты печатаются `not found` и не ошибка. Удаление Tag, Device, Environment и пар не спрашивает подтверждения — они названы явно. Подтверждение остаётся только для Project/Library, уходящих со всем содержимым, с `--yes` и запретом stdin без подтверждения. Скрытых каскадов и автоотвязок нет; серверные запреты — страховка.

## diff

`diff` печатает только изменения, по одной строке с реально меняющимися полями:

```text
+ tag/device.speed
~ tag/device.speed (type integer→string, supplier →sim)
~ device/sim (comment, config)
~ environment/bench (devices.sim.params)
- device/old
```

Порядок — по манифесту, prune в конце по именам. Код выхода: `0` — нет изменений, `1` — есть изменения, `>1` — ошибка. Unchanged скрыт. Сравнение `config` и `params` — семантическое (разобранный JSON), а не по исходным байтам, чтобы форматирование и порядок ключей не создавали ложных изменений.

## get

- `get devices` и `get environments` с `-o table|yaml`, без фильтров. Вывод сортируется по имени.
- Таблицы минимальны: `get devices` — NAME, PROTOCOL, COMMENT, VERSION; `get environments` — NAME, COMMENT, DEVICES (число пар), VERSION. VERSION — общий Version Draft; токены и разворот config/params не показываются.
- `get tags` получает колонку SUPPLIER — имя Device или `—`, когда пишут люди; UUID разрешается локально по списку Device проекта. DESCRIPTION в таблицу не добавляется.
- `get -o yaml` — полное желаемое состояние, не патч: у Tag всегда явно пишутся `description` (даже пустая) и `supplier` (имя Device или `null`); у Environment всегда пишется `spec.devices`, даже `{}`; у Device всегда пишутся `comment` и `config`, включая `""` и `{}`. YAML-вывод пригоден для `apply -f`.

## Клиент, примеры и документы

- `internal/apiclient` получает недостающие операции: создание/обновление/удаление Device, Environment и пары, обновление определения Tag. REST-маршруты и `contract/api/v0` не меняются.
- `internal/growctl/manifest.go` — разбор и валидация новых kind'ов и полей Tag; `plan.go`/`cli.go` — план, prune, delete и diff; `client.go`/`get.go` — вызовы и вывод.
- Новый пример `tests/manifests/example_device.yaml`: Tag, Device `simulation` и Environment с парой, демонстрирующие двухфазный порядок. `example_tags.yaml` остаётся на старом apiVersion как проверка совместимости.
- `AGENTS.md` уже обновлён: engineer-инструментам разрешены value objects `device` (имена, протокол, конфиг `simulation`). Дополнить `CHANGELOG.md`.
- Bruno-коллекции не меняются: REST не меняется. `TestBrunoCollection` остаётся страховкой существующих маршрутов.

## Тесты

- `manifest_test.go`: новые kind'ы, обязательные поля, неизвестные поля, дубликаты, `null` против отсутствующего поля, старые apiVersion, валидация конфига `simulation` доменными value objects.
- Тесты планировщика как чистых функций: apply/diff/delete/prune, двухфазный порядок, предпроверка ссылок, типов и supplier у конфига `simulation`, prune по kind и с `--pattern/--regex`, ошибки одним списком.
- `growctl_e2e_test.go` против настоящего API через `servertest`: Project → Tag/Device/Environment в одном apply, повторный apply без изменений, update определения Tag, Environment Device, prune, delete -f, get table/yaml, `409 draft_conflict` без автоповтора.
- Схемы: `make schemas` и тесты контракта подтверждают manifest 0.6; старая 0.5 остаётся замороженной.

## Приёмка

- `make build`, `make test`, `make bruno_test` проходят.
- Старые манифесты (`tests/manifests/example_tags.yaml`, `example_library.yaml`) применяются без изменений поведения.
- Новый пример применяет Tag, Device и Environment за один запуск и остаётся неизменным при повторе; `diff` после apply пуст и выходит с кодом 0.
- UI не затрагивается, отдельных браузерных сценариев нет; сервер после проверки запущен по правилу 13 AGENTS.md.

## Вне объёма

- Изменения REST/`contract/api/v0` и UI (задача 66).
- Управление Device Token: выпуск, отзыв и ротация остаются API/UI, манифест токен не хранит.
- Типизация `EnvironmentDeviceParams` до первого сетевого протокола.
- Автоматические Save/Deploy: growctl правит Draft, публикация остаётся явной (`save`, `deploy --saved-state`).

## Связанное

- Задача 34, часть 4 — REST, к которому обращается growctl.
- Задачи 68/102 — supplier и `PUT /tags/{id}`; задача 69 — типизированный конфиг `simulation`; зависимости закрыты.
- Задача 66 — UI устройств, окружений и токенов.
- Задача 14 — исходная постановка growctl.
- `docs/adr/0005-contract-schema-versioning.md`, `docs/adr/0028-growctl-manifests-name-project-content-by-natural-key.md`.

## Comments

- 2026-11-01 (grilling задачи 34): выделено из задачи 34 вместе с UI; спецификация — за инженером.
- 2026-11-07: после 72_8 growctl работает без Check in/out; apply правит Draft, публикация — save → release → deploy. Выполнять после 72_8, чтобы не переписывать команды дважды.
- 2026-11-15: сверено с кодом. Версия манифестов уже 0.5 (`libraryImports`), Release больше нет: путь — `apply` → `save`, `deploy --commit N`, а импорт Library — номер сохранённого состояния в `spec.libraryImports`. Зависимости 34_4 и 72_8 закрыты — `Blocked by` убран.
- 2026-12-02 (grilling): поставщик объявляется в манифесте Tag полем `spec.supplier` по имени Device; список поставляемых Tag'ов в Device не дублируется, а `Device.spec.config.tags` остаётся конфигурацией протокола. Поле трёхпозиционное: ключ отсутствует — у существующего Tag поставщик не меняется (у нового его нет), имя — назначить/сменить Device, `null` — снять поставщика; пустой строки и служебного `people` нет.
- 2026-12-02 (grilling): Environment Device объявляется внутри `kind: Environment`, отдельного kind нет. `spec.devices` — карта по имени Device; значение — объект с обязательным `params` (допускается `{}`), как в REST. Отсутствующий `spec.devices` не управляет парами; присутствующая карта создаёт/обновляет перечисленное, а неперечисленное удаляется только с `--prune` (`devices: {}` + `--prune` отвязывает все Device этого Environment).
- 2026-12-02 (grilling): `kind: Device` содержит обязательный `spec.protocol` и YAML-объект `spec.config` в JSON-форме протокола (не строку). `comment` и `config` можно опустить: это `""` и `{}`, в том числе при обновлении. Device Token и параметры Environment в Device не входят.
- 2026-12-02 (grilling): `apply` обновляет существующие Device и Environment, а также полное определение существующего Tag через `PUT /tags/{id}`: TagType, description и supplier; ограничение «только supplier» отклонено.
- 2026-12-03 (grilling): смена TagType у существующего Tag — обычное update-действие `apply`, без отдельного флага или подтверждения. `diff` показывает её; сервер в той же правке Draft удаляет несовместимые PortBindings, а состояние сбрасывает следующий Deploy (ADR 0011, amendment 2026-11-22).
- 2026-12-03 (grilling): `spec.description` манифеста Tag трёхпозиционное, как supplier: ключ отсутствует — описание существующего Tag не меняется (у нового его нет), пустая строка — очистить, непустое значение — задать/обновить. Старые манифесты без поля не стирают описание, внесённое через UI/API.
- 2026-12-03 (grilling): `apply --prune` удаляет отсутствующие Device и Environment **по kind**: манифест с хотя бы одним `kind: Device` прунит прочие Device проекта, с `kind: Environment` — прочие Environment; манифест одного kind другой не трогает. Удаление Device, у которого остались Tag или пара с Environment, падает от сервера, без каскада.
- 2026-12-03 (grilling): порядок одного `apply` при новых Device и новых Tag — двухфазный, из-за цикла «конфиг Device ссылается на Tag, supplier Tag — на Device»: сначала Tag без supplier (имя, description, TagType), затем Device с полным конфигом, затем supplier у Tag, затем Environment и пары Environment Device. Промежуточное состояние — Device ещё не поставляет Tag, а не Device с пустым конфигом; порядок не завязан на допустимость пустого конфига у протокола.
- 2026-12-03 (grilling): `delete -f` Environment идёт по явному списку `spec.devices`: сначала перечисленные пары, затем сам Environment. Если у Environment остались необъявленные пары, весь план отвергается до первого изменения с их списком; скрытого каскада нет, серверный запрет остаётся страховкой.
- 2026-12-03 (grilling): `delete -f` Device чистит только объявленное: сначала Tag'и, задекларированные в том же манифесте, и пары, названные в `spec.devices` задекларированных Environment, затем сам Device. Оставшиеся необъявленные поставленные Tag или пары отвергают весь план до первого изменения со списком ссылок; скрытых отвязок и каскадов нет.
- 2026-12-03 (grilling): `spec.comment` Environment — скаляр полного определения, как у Device: отсутствие означает пустую строку и при обновлении очищает комментарий. Отдельного трёхпозиционного состояния нет; `spec.devices` — другое правило, потому что у карты ссылок есть явный сигнал `devices: {}`.
- 2026-12-03 (grilling): Device и Environment привязываются к проекту по правилам Tag: опциональный `metadata.project`, иначе `--project`, единственный задекларированный `kind: Project` или контекст; явное `metadata.project` и `--project` должны совпадать, манифесты разных проектов в одной команде — ошибка. Один `apply` работает в одном проекте.
- 2026-12-03 (grilling): план делает полную предпроверку целостности до первого изменения: `supplier` и ключи `spec.devices` должны указывать на существующий Device или Device из того же манифеста; конфиг `simulation` — на существующий Tag или Tag из того же манифеста, с совместимым по TagType паттерном; ссылка выживающего объекта на удаляемый этим же планом — ошибка. Все противоречия собираются сразу и выводятся детерминированно по именам; сервер остаётся страховкой от гонок.
- 2026-12-03 (grilling): `diff` печатает по одной строке на изменение с кратким списком реально меняющихся полей: `~ tag/name (type integer→string, supplier →sim)`, `~ device/sim (comment, config)`, `~ environment/bench (devices.sim.params)`; создания — `+`, prune/delete — `-`; unchanged скрыт. Порядок — по манифесту, prune в конце по именам; код 1 при любом изменении, 0 без изменений, >1 при ошибке.
- 2026-12-03 (grilling): при `409 draft_conflict` `apply` останавливается на первом отказе, печатает уже выполненные шаги и причину, без автоповторов. Каждая операция берёт свежий Version Draft; повторный запуск идемпотентно доводит план.
- 2026-12-03 (grilling): `delete -f` исполняется после плана и предпроверки в порядке Tag → пары из `spec.devices` → Environment → Device → Project/Library; отсутствующие объекты печатаются `not found` и не ошибка. Удаление Tag, Device, Environment и пар не спрашивает подтверждения — они названы явно; подтверждение остаётся только для Project/Library, уходящих со всем содержимым, с `--yes` и запретом stdin без подтверждения.
- 2026-12-03 (grilling): `get` расширяется минимально и симметрично `get tags`: `get devices` и `get environments` с `-o table|yaml`; YAML — готовые манифесты `kind: Device` / `kind: Environment` (Environment со всеми текущими парами в `spec.devices`), пригодные для `apply -f`. `get tags -o yaml` дорабатывается до полного определения: `description` и `supplier` по имени Device. Токены в `get` не попадают — их нет в ответах Device.
- 2026-12-03 (grilling): `get -o yaml` — полное желаемое состояние, не патч: у Tag всегда явно пишутся `description` (даже пустая) и `supplier` (имя Device или `null`); у Environment всегда пишется `spec.devices`, даже `{}`; у Device всегда пишутся `comment` и `config`, включая `""` и `{}`.
- 2026-12-03 (grilling): growctl валидирует имена Device/Environment, протокол и конфиг `simulation` доменными value objects `internal/server/domain/device` (`DeviceName`, `EnvironmentName`, `DeviceProtocol`, `SimulationConfig`), как уже разрешено engineer-инструментам; сервисы, репозитории и REST-слои не импортируются.
- 2026-12-03 (grilling): `apply --prune`, удаляя Environment, сначала прунит все его пары Environment Device, затем сам Environment — явное следствие `--prune`, не скрытый каскад. Без `kind: Environment` prune Environment не запускается и пары не трогает.
- 2026-12-03 (grilling): prune идёт после всех созданий и обновлений, в порядке обратном зависимостям: Tag → пары Environment Device → Environment → Device. Порядок остальных kind'ов не меняется. Device, всё ещё заблокированный необъявленной ссылкой, останавливает план с ошибкой сервера — без автоотвязки.
- 2026-12-03 (grilling): табличный режим `get` остаётся минимальным: `get devices` — NAME, PROTOCOL, COMMENT, VERSION; `get environments` — NAME, COMMENT, DEVICES (число пар), VERSION. VERSION — общий Version Draft; токены и разворот config/params в таблице не показываются.
- 2026-12-03 (grilling): табличный `get tags` получает колонку SUPPLIER — имя Device или `—`, когда пишут люди; UUID разрешается локально по списку Device проекта. DESCRIPTION в таблицу не добавляется — он есть в YAML.
- 2026-12-03 (grilling): architectural decision записана в `docs/adr/0028-growctl-manifests-name-project-content-by-natural-key.md`: манифесты называют содержимое проекта естественными ключами (Device/Environment по имени, ссылки — по имени), UUID остаётся внутренним идентификатором REST; пустая карта ссылок отличается от отсутствующей, а удаление не идёт по ссылкам молча.
- 2026-12-03 (grilling): `--pattern`/`--regex` остаются «зоной ответственности» prune и теперь ограничивают prune Tag, Device и Environment по имени. Обновления и создания фильтр не трогает; пары остающегося Environment прунятся по имени его Device, пары исчезающего Environment уходят вместе с ним.
- 2026-12-03 (grilling): `get devices` и `get environments` сортируют вывод по имени, как `get tags`, в table и YAML; порядок создания остаётся делом REST и UI.
- 2026-12-03 (DDD-аудит): конфиг `simulation` может называть Tag, поставщиком которого Device не является, — сервер примет, но Gateway получит 403. Решено: для выживающих Device и Tag предпроверка требует, чтобы каждая запись `Device.spec.config.tags` в желаемом состоянии имела поставщиком этот Device; если Device или Tag удаляется планом, несоответствие не мешает. Серверный инвариант не добавляется.
- 2026-12-04: задача 66 разбита на части `66_1`–`66_3`; `66_1` добавляет в `internal/apiclient` недостающие операции Device, Environment, пары и токенов и маршрут `GET /projects/{id}/device-tokens` (SchemaVersion API 0.50). Эта задача их переиспользует: перед началом сверить, что `66_1` влита.
- 2026-12-03: спецификация собрана по грилингу, файл переведён в `ready-for-agent`; ADR 0028 записан. DDD-аудит пройден: новых агрегатов нет, все записи идут существующими REST-операциями Draft (одна операция — один DraftChange и один Version), скрытых каскадов нет, growctl импортирует только value objects, роли сервера не пересекаются.
