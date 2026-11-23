# Detail у 400 для invalid input без внутренних обёрток
Status: ready-for-agent
Priority: 1

Появилось при разборе задачи 22. Ответ 400 на `application.ErrInvalidInput` и `runtimeapp.ErrInvalidInput` отдаёт полный `err.Error()`, например «cannot create scene: name: …» или «cannot save scene: type_id: widget type not found». Префикс поля клиенту полезен, но сервис добавляет его то снаружи `invalidInput()` (`"type_id: %w"`), то внутри, а вокруг стоят обёртки сервиса («cannot create scene:»). Поэтому без правки application вырезать его чисто не получится.

- Сделать так, чтобы сервис отмечал invalid input с полем и сообщением, например публичным типом ошибки с `Field`. Тогда restapi строит `detail` «field: сообщение» без обёрток сервиса.
- Публичный `InvalidInputError` с `Field` добавить в оба application-пакета (Engineering и Runtime); `Error()` возвращает только исходное сообщение, а поле хранится отдельно.
- Пройти все вызовы `invalidInput` и назначить им поле в snake_case по JSON-запросу (`name`, `type_id`, `version`, `name_pattern` и т. п.); для составного поля использовать читаемое имя вроде `width, height`.
- В restapi извлекать ошибку через `errors.As` и строить `detail` как «field: сообщение», не передавая клиенту обёртки сервиса.
- Полевые ошибки отдельным расширением Problem Details (`errors[]`) не добавлять; `contract/api/v0`, SchemaVersion и `make schemas` не требуются.
- Поправить ожидания `detail` в тестах обработчиков и проверить, что существующая передача `detail` без изменений устраивает growctl, симулятор и PWA.
- Коды ответов не меняются.

## Comments

- 2026-11-15: сверено с кодом после цепочки 85. Всё описанное в силе: `restapi/errors.go` отвечает `NewBadRequest(err.Error(), …)` на оба сентинела (Engineering и Runtime), `invalidInput()` по-прежнему ставит префикс поля в разных слоях, обёртки сервиса остаются.
