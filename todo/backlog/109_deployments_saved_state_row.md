# Строка saved state на странице Deployments

Status: needs-triage
Priority: 3

Рефакторинг из ревью ветки `101_ui_refinement` (Standards, «поводы для
обсуждения»). Одна разметка строки сохранения вместо копии; поведение страниц не
меняется.

## Что не так

Страница Deployments рисует сохранение своей копией разметки строки saved states:

- `internal/server/interface/ui/project/deploy.go:410-475` (`renderDeployRow`) —
  время, номер и название, метки, автор, действие;
- та же строка в `internal/server/interface/ui/savedstates/screen.go:286-333`
  (`renderRow`: `Row{Number, Title, Author, SavedAt, Labels}`, Load и
  необязательный Download).

Отличия только в действии (Deploy/Running вместо Load), префиксе `data-*` и
источнике строки (`SavedStateResponse` против `savedstates.Row`). Из-за копии
`deploy.go` растёт, а изменения строки сохранений приходится повторять дважды.

## Что сделать

- Вынести общую оболочку строки в `savedstates` (компонент или функция) с
  параметрами:
  - `Number`, `Title`, `Author`, `SavedAt`, `Labels`;
  - слот действий справа (Load/Download или Deploy/Running);
  - префикс `data-*` атрибутов (`data-saved-state-*` и
    `data-saved-state-deploy-*`), чтобы существующие тесты и селекторы жили.
- `Screen.renderRow` и `Project.renderDeployRow` собирают строку из этой
  оболочки; состояние и команды остаются у своих компонентов.
- Если после этого `deploy.go` остаётся большим, механически вынести страницу
  Deployments в `deployments_page.go` без изменения кода.

## Что не меняется

- подтверждение Deploy, маркер Running, фильтр по метке, счётчики выбранного
  деплоймента;
- скачивание project file сохранения — только на странице saved states;
  скачивание документа деплоймента — только на странице Deployments;
- `data-*` атрибуты, на которые опираются `deploy_test.go`,
  `deploy_window_test.go`, `deployments_test.go` и тесты `savedstates`.

## Приёмка

- `make build`, `make test` зелёные.
- Разметка строки существует в одном месте; тесты страниц проходят без
  переписывания селекторов.

## Comments

- 2026-11-22: выделено из ревью `101_ui_refinement`; идёт после 107–108, потому
  что живёт в том же пакете `ui/project`.
