# Project file — на странице сохранённых состояний, Deployments — как saved states

Status: done
Priority: 1

Страница Project file убрана: скачивание и загрузка project file переехали на
страницу сохранённых состояний, Deploy файла из UI убран (только сохранение, на
странице Deployments), а сама страница Deployments нарисована по образцу
saved states — одна шапка и один список.

## Решение

Принято 2026-11-22 (вопрос о содержимом Deployments задан один за ход, правило 7):
история деплойментов и сохранения для Deploy остаются, но в виде страницы
saved states — шапка с названием, один прокручиваемый список, строки одного
вида (время, название, автор, действия иконками).

- **Скачивание** project file: строка Draft (документ Draft) и каждая строка
  сохранения — на странице сохранённых состояний. Документ деплоймента
  скачивается на странице Deployments (это не project file страницы).
- **Загрузка**: `Open a file…` в шапке страницы сохранённых состояний, с
  подтверждением (имя, схема, проект, счётчики), предупреждением и списком
  `file_issues`; после открытия страница остаётся, содержимое/стек/история
  перечитываются. Выбранный файл — одноразовый: уход со страницы его сбрасывает.
- **Deploy файла** из UI убран; маршрут `POST …/projectfile/deploy` остаётся в
  API (и в Bruno), PWA им не пользуется.
- **Страница Project file** удалена: `screenProjectFile`, её отрисовка, кнопка
  панели и шаг навигационной строки.
- **Contracts/API/Bruno**: без изменений — только UI и документы.

## Что сделано

- `savedstates/screen.go`: `OnDownloadDraft`, `OnDownload`, `HeaderExtra`,
  `Notice`; иконки скачивания в строке Draft и в строках сохранений.
- `project/projectfile.go`: страница заменена набором действий — скачивание
  Draft/сохранения/деплоймента, `pickProjectFile`, `openPendingProjectFile`,
  `renderProjectFileOpenButton`, `renderProjectFileNotice`,
  подтверждение и список проблем.
- `project/saved_states.go`: страница сохранённых состояний получает действия с
  файлом; `closeHistory` сбрасывает выбранный файл.
- `project/deploy.go`: страница Deployments — шапка и один список; строки
  истории и строки сохранений в виде строк saved states; скачивание сохранения
  убрано (переехало), у деплоймента — иконка.
- `uiutil`: `IconDownload` вместо `IconFile`.
- тесты: `TestSavedStatesPage_*`, `TestDeploymentsPage_*`,
  `TestScreens_DeploymentsIsAPage`; обновлены `deploy_window_test.go`.
- документы: ADR 0018 (поправка), `docs/architecture/interface.md`, CHANGELOG.

## Comments

- 2026-11-22: страница Deployments сохранила выбор строки и сводку документа —
  это не мешает образцу saved states, но даёт счётчики выбранного деплоймента.
