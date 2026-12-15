# History: выгрузка и воспроизведение PlaybackFile
Status: ready-for-agent
Priority: 3
Blocked by: 46_2, 46_3, 47
Parent: 46_playbackfile
Part: 4/4
Closes parent: yes

UI-часть. Спецификация — `46_playbackfile.md` (раздел «History», amendment 2026-12-14).

- **Выгрузка.** В History живого Project — кнопка «Выгрузить PlaybackFile»: диалог с двумя полями «с … по …» (локальное время, на сервер RFC 3339) и пресетами «час / 24 ч / 7 дней / видимый диапазон шкалы»; по умолчанию видимый диапазон, иначе 24 ч. Подтверждение скачивает `.gscplayback` через `GET …/projects/{id}/playback-file`. Ошибки 400/404 показываются сообщением, не тостом-молчанием.
- **Открытие.** В меню проектов History — «Открыть PlaybackFile…» с выбором файла; после `POST /playback-files` History сразу переходит на новую сессию. Секция «Playback» в меню показывает загруженные сессии: «Playback: <имя> · <период>», время загрузки, «удалится в …», × с подтверждением (`DELETE`). Живые Project'ы и файлы не смешиваются, даже при совпадении `project_id`.
- **Источник данных.** History получает параметризацию источника (живой Project или playback id): чтение идёт в `…/playback-files/{id}/operation|journal|activity`, шкала ограничена `[from, to]`, правый край подписан «конец файла», SSE не подписывается, курсор стартует на конце, лента Journal и перемотка работают как в живой History.
- **Activity.** Наложение на сцену, обе ленты (`Both`/`Journal`/`Actions`), фильтры по автору/типу/Scene, Scene-бейджи и переход по `open_scene` работают теми же компонентами, что в 47; источник — `activity.state` и страницы `…/playback-files/{id}/activity`; live-SSE не открывается; капы длительности (hover 10 с, select/scene 5 мин) — как в 47.
- **Истечение.** Первый 404 во время просмотра — возврат в меню с сообщением «Файл закрыт или истёк»; автоперехода на живой Project нет; экспорт из playback-источника не предлагается.
- **Operation** не меняется и playback-источника не видит.
- **Тесты** `internal/server/interface/ui/history`: источник в запросах (operation/journal/activity), границы шкалы, подпись края, отсутствие SSE, activity-наложение и лента, возврат по 404, диалог периода и список сессий; `make build`/`make test` зелёные, затем браузерная проверка через `chrome-devtools` (правило 9).
- `GLOSSARY.md` — уточнить `PlaybackFile` и добавить «Playback source» и «Open a PlaybackFile»; `docs/architecture/interface.md` — экран History и playback-источник; `CHANGELOG.md` — запись задачи.
