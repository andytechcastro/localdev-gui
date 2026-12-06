# ADR-0002 — Stack GUI: Fyne v2.8.3 (Go puro, cero Node). Estado: **Accepted 2026-12-06**

## Contexto
El estándar localdev (v0.1.4→v0.1.5) expone contrato machine-readable
(`just contract`, schema 1: 22 recetas root + 15 meta), locks por repo
stale-safe y `quote()` en recetas con args. La GUI debe ser cliente del
CLI, no un fork de su lógica, corriendo en portátiles 16 GB junto a
k3d+Docker+IDE. Opciones auditadas (memo S1): Fyne v2, gioui, webview,
HTTP-sidecar, TUI. Fyne v3 **no existe** (pkg.go.dev 404; línea estable
v2.8.x, pin **v2.8.3**, 2026-11-20/27).

## Decisión
**Fyne v2.8.3 exacto**, Go 1.23+, CGO solo en build (runners CI), cero
Node en toda la cadena (fyne CLI v1.7.5 e fyne-cross son Go), UI thin
sobre hexágono propio (domain/port/usecase; `os/exec` confinado a
`internal/adapter/*` por gate).

## Números MEDIDOS (no inventados — este repo, 2026-12-05/06)
| Métrica | Valor | Fuente |
|---|---|---|
| RSS spike (tabla 200 + 4 streams, cota 5 000) | **221.2 MiB** pico/final; idle 208.7 | docs/spike.md, DISPLAY real :1 |
| RSS sin cota | 249.5 MiB; **+32.7 MiB por 200 k líneas** (~165 MiB/M) | spike.md modo UNBOUNDED |
| Kill-gate | RSS ≤300 MiB → **PASS** (margen 79 MiB) | spike.md |
| e2e app completa (4 streams reales demo-dev) | **221.6–230.2 MiB** peak (cota interna de decisión 273, techumbre 500) | docs/e2-out.log + logs S4b/S6 |
| Throughput streams | 4 × ~3.8 k líneas/s sostenidas (objetivo 5 k; techo sleep-granularity medido) | spike.md |
| ring | cota **5 000 líneas/svc**, drop-oldest, no-blocking | internal/ring + tests |
| Cold-up de clon standalone (estándar, referencia de plan) | 135 s | informe S del plan |
| edit→servido (referencia de plan) | 6 s caliente / 17–20 s publicado | informe S del plan |
| install standalone (referencia de plan) | 1–9 s | informe S del plan |
| umbrella (referencia de plan) | ~2 m 15 s | informe S del plan |
| kill de grupo | SIGINT a -pgid deja supervivientes (trampa SIG_IGN POSIX, 2/4); **TERM→2 s→KILL por grupo = 0 supervivientes** | adapter/proc tests |
| pack linux | tar.xz 16.0 MB (`fyne package`) | spike.md |
| pack darwin | exige SDK (fyne-cross) o runner macOS — CI macos-14 | spike.md + release.yml |

## Leyes operativas de la GUI (aceptadas, todas con test o gate)
1. **Clean-in-single-site**: todo ANSI/CRLF se normaliza en `usecase.Clean`,
   un solo punto (bombeo de streams y salidas de Runner); el ring y los
   widgets jamás ven escapes crudos (test CSI+OSC52).
2. **Sin `--` fiable en just 1.59** (medido: se consume/ordena recetas): la
   defensa es filtro de args que empiezan por `-` + whitelist
   `^[a-z0-9][a-z0-9._-]{0,62}$` en logs y nombres de proyecto
   (regex literal del estándar + rechazo `/ \ ~ ..`).
3. **rc del consumidor sin pipes**: `Runner` captura `ExitError.ExitCode()`
   del proceso tras `Wait` real (grep CERO_PIPES es gate); rc≠0 es
   RESULTADO, no error de llamada. Refutación rc-D4 documentada (S4b).
4. **NUNCA `just use`**: cada invocación lleva `LOCALDEV_PROJECT=<p>` +
   CWD absoluto; `.active` no se toca (invariante dura, assert en tests).
5. **Stop de negocio, no señales**: apagar = `just off` / `just down`
   (F13); las señales solo abortan lecturas y siempre por GRUPO escalonado.
6. **Palette = solo recetas declaradas**: se deriva de `just contract`
   (y dumps por repo); lo no declarado se oculta, sin hardcodeos.
7. **Degenerado = error etiquetado, sin fallback**: rc=2 `DEGENERADO`
   (contract.sh v0.1.5) propaga error con procedencia; NUNCA cae a
   template (palette fantasma medida y eliminada); fallback clásico
   (pre-v0.1.4) solo con aviso visible (`Contrato.Warnings`).
8. **Locks**: vivo-ajeno = "EXTERNO NO TOCAR" (botones deshabilitados,
   cero señal); stale (pid+lstart) = reemplazable con aviso; la GUI jamás
   borra un lock ajeno.
9. **Tema**: variante B única (azulado editor), tokens 12 constantes;
   toda clave no listada delega a `DefaultTheme` (regla anti-marcos-blancos).

## Consecuencias
- Binarios sin firmar a propósito (decisión dueño): macOS exige
  `xattr -d com.apple.quarantine` documentado; Windows fuera de scope.
- 3 plataformas ≠ 1 build: CGO real → 2 runners (linux, macos-14).
- Churn v2.x: pin exacto + bump deliberado trimestral (misma ley del
  estándar: "bump deliberado, nunca flotante").
