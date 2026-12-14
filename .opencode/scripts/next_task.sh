#!/usr/bin/env bash
# Очередь задач: какой файл из todo/backlog брать следующим.
# Порядок: таблица «## P1» из todo/PRIORITY.md (колонка «Задача»), затем остальной
# backlog по строке `Priority:` и номеру (docs/agents/issue-tracker.md).
# Родители со строкой `Parts:` — спецификации, а не работа: пропускаются, их части — нет.
#
# Режимы:
#   next_task.sh        первая задача со `Status: ready-for-agent`; первая же заблокированная
#                       или неготовая останавливает очередь (/kx_auto, /kx_prep)
#   next_task.sh --any  первая открытая задача с закрытыми `Blocked by:`, любой статус (/kx_branch)
#
# Печатает `NEXT=<файл>` либо пустой `NEXT=` и `STOP=<причина>`; строки `SKIP ...`
# поясняют пропуски. `wontfix` пропускается: решение по нему уже принято;
# строка `Deferred:` — тоже, пока её не уберут.

cd "$(git rev-parse --show-toplevel)"

any=0
[ "${1:-}" = "--any" ] && any=1

# 1. Порядок P1 из todo/PRIORITY.md: строки таблицы раздела «## P1», колонка «Задача».
priority=""
if [ -f todo/PRIORITY.md ]; then
  priority=$(awk '/^## P1/{f=1; next} /^## /{f=0} f' todo/PRIORITY.md \
    | awk -F'|' 'NF > 2 { for (i = 2; i <= NF; i++) { gsub(/^[ \t]+|[ \t]+$/, "", $i); if ($i ~ /^`[^`]*\.md`$/) { gsub(/`/, "", $i); print $i; break } } }' \
    | awk '!seen[$0]++')
fi

# 2. Убираем из P1 задачи, уже перенесённые в done.
filtered=""
for name in $priority; do
  [ -f "todo/done/$name" ] || filtered="$filtered
$name"
done
priority=$(printf '%s\n' "$filtered" | awk 'NF && !seen[$0]++')

# 3. P1 первыми, затем остальной backlog по строке `Priority:` и номеру.
rest=""
for f in todo/backlog/*.md; do
  [ -e "$f" ] || continue
  p=$(grep -m1 '^Priority:' "$f" | sed 's/^Priority:[[:space:]]*//' || true)
  rest="$rest
${p:-3} $(basename "$f")"
done
rest=$(printf '%s\n' "$rest" | sort -V | awk '{print $2}')

ordered=$(printf '%s\n%s\n' "$priority" "$rest" | awk 'NF && !seen[$0]++')

for name in $ordered; do
  if [ -f "todo/backlog/$name" ]; then
    f="todo/backlog/$name"
  elif [ -f "todo/done/$name" ]; then
    continue
  else
    echo "NEXT="
    echo "STOP=P1-файл $name не найден ни в todo/backlog, ни в todo/done"
    exit 0
  fi

  # Родитель со строкой Parts: — спецификация, а не работа: пропусти и проверь части.
  if grep -q '^Parts:' "$f"; then
    echo "SKIP parent: $f"
    missing=""
    for p in $(grep -m1 '^Parts:' "$f" | sed 's/^Parts:[[:space:]]*//' | tr ',' ' '); do
      if compgen -G "todo/backlog/${p}.md" >/dev/null || compgen -G "todo/done/${p}.md" >/dev/null; then
        :
      else
        missing="$missing $p"
      fi
    done
    if [ -n "$missing" ]; then
      echo "NEXT="
      echo "STOP=у родителя $(basename "$f") нет частей:${missing} (спека не влита?)"
      exit 0
    fi
    continue
  fi

  status=$(grep -m1 '^Status:' "$f" | sed 's/^Status:[[:space:]]*//' || true)
  blocked=$(grep -m1 '^Blocked by:' "$f" | sed 's/^Blocked by:[[:space:]]*//' || true)

  if [ "$status" = "wontfix" ]; then
    echo "SKIP wontfix: $f (решение принято — файлу место не в backlog)"
    continue
  fi

  if grep -q '^Deferred:' "$f"; then
    echo "SKIP deferred: $f (отложена до снятия строки Deferred:)"
    continue
  fi

  open_blockers=""
  if [ -n "$blocked" ]; then
    for b in $(echo "$blocked" | tr ',' ' '); do
      if compgen -G "todo/done/${b}.md" >/dev/null || compgen -G "todo/done/${b}_*.md" >/dev/null; then
        :
      else
        open_blockers="$open_blockers $b"
      fi
    done
  fi

  # Спроектированная версия задачи могла остаться в невлитой ветке:
  # тогда STOP — не приговор, а подсказка.
  hint=""
  for br in $(git for-each-ref --format='%(refname:short)' refs/heads); do
    [ "$br" = path ] && continue
    git merge-base --is-ancestor "$br" path 2>/dev/null && continue
    if git show "${br}:${f}" 2>/dev/null | grep -q '^Status: ready-for-agent'; then
      hint="$hint $br"
    fi
  done
  suffix="${hint:+ (спроектирована в ветке:${hint} — влить)}"

  if [ "$any" = 0 ]; then
    if [ -n "$open_blockers" ]; then
      echo "NEXT="
      echo "STOP=задача $(basename "$f") заблокирована:${open_blockers}${suffix}"
      exit 0
    fi
    if [ "$status" != "ready-for-agent" ]; then
      echo "NEXT="
      echo "STOP=задача $(basename "$f") не готова для агента (Status: ${status:-<нет>})${suffix}"
      exit 0
    fi
  else
    if [ -n "$open_blockers" ]; then
      echo "SKIP blocked: $(basename "$f") — ждёт:${open_blockers}"
      continue
    fi
  fi

  echo "NEXT=$f"
  exit 0
done

echo "NEXT="
echo "STOP=в backlog не осталось подходящих задач"
