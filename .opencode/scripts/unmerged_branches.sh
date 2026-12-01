#!/usr/bin/env bash
# Невлитые в path локальные ветки с классом готовности к вливанию
# (подготовка /kx_auto и /kx_prep):
#   FF   <ветка>  — только документы (todo/, docs/adr/, корневые *.md) и строго впереди path:
#                   git merge --ff-only <ветка>
#   SPEC <ветка>  — только документы, но разошлась с path:
#                   git rebase path в ветке, затем снова этот скрипт и git merge --ff-only
#   CODE <ветка>  — трогает код, впереди path или разошлась с ним:
#                   не вливать, разбирает человек

cd "$(git rev-parse --show-toplevel)"

for b in $(git for-each-ref --format='%(refname:short)' refs/heads); do
  [ "$b" = path ] && continue
  git merge-base --is-ancestor "$b" path 2>/dev/null && continue      # уже в path
  if git diff --name-only "path...${b}" | grep -qEv '^(todo/|docs/adr/|GLOSSARY\.md|AGENTS\.md|CHANGELOG\.md)'; then
    echo "CODE $b"                                                    # трогает код — не вливать
  elif git merge-base --is-ancestor path "$b" 2>/dev/null; then
    echo "FF   $b"                                                    # только документы, впереди path
  else
    echo "SPEC $b"                                                    # только документы, разошлась
  fi
done
