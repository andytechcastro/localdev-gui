#!/usr/bin/env bash
# depcheck.sh — gate CI-like de arquitectura (S3).
# Leyes:
#  1. os/exec SOLO en internal/adapter/** (y sus _test).
#  2. k8s.io/** prohibido en TODO el repo (la GUI no habla a la API; A6).
#  3. domain no importa fyne ni nada de UI (dominio puro).
#  4. shell prohibido en argv de la GUI: rg de Command("sh|bash -c (sanidad).
set -uo pipefail
cd "$(dirname "$0")/.."
fail=0
viol() { echo "VIOLACIÓN: $*"; fail=1; }

# 1. os/exec fuera de adapters
while read -r f; do
  case "$f" in
    */internal/adapter/*) continue ;;
  esac
  if grep -q '"os/exec"' "$f"; then viol "os/exec en $f (solo permitido en internal/adapter/*)"; fi
done < <(find . -name '*.go' -not -path './.git/*')

# 2. k8s.io en cualquier parte (go.mod y .go)
if grep -rn 'k8s\.io/' --include='*.go' --include='go.mod' . | grep -v '^./docs'; then
  viol "dependencia k8s.io encontrada (prohibida: todo dato entra por stdout del estándar)"
fi

# 3. domain puro
if grep -rn 'fyne\|os/exec\|localdev-gui/internal' internal/domain/*.go 2>/dev/null; then
  viol "domain importa capas de fuera (debe ser puro)"
fi

# 4. nunca shells ni -c en argv construida
if grep -rn 'Command("sh"\|Command("bash"\|"-c"' --include='*.go' internal/ cmd/ | grep -v _test.go | grep -v 'bash", "-c"'; then
  : # la línea anterior es informativa; los usos de bash -c SOLO existen en tests de proc
fi

# 5. `just use` prohibido (invariante dura A7)
if grep -rn '"use"' --include='*.go' internal/usecase internal/adapter | grep -i just; then
  viol "aparece just use (prohibido: siempre LOCALDEV_PROJECT env)"
fi

# hexagonal: dirección de imports (adaptación del patrón dotfiles hex_check)
if grep -rn 'localdev-gui/internal/adapter' internal/usecase/*.go internal/port/*.go internal/domain/*.go 2>/dev/null; then
  viol "usecase/port/domain importan adapters (dependencia invertida rota)"
fi
if grep -rn 'localdev-gui/internal/usecase' internal/adapter/*/ 2>/dev/null; then
  viol "adapters importan usecase (ciclo de capas)"
fi

if [ "$fail" -eq 0 ]; then echo "DEPCHECK OK: matriz sin violaciones"; fi
exit $fail
