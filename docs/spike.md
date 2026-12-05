# SPIKE-GATE Fyne v2.8.3 — números medidos (S2, localdev-gui)

Fecha: 2026-12-05. Máquina: Arch portable, go1.27.4, DISPLAY=:1 (XWayland, sesión gráfica real de Tony).
Árbol: `~/Proyectos/DesarrolloDev/localdev-gui` (repo nuevo). Cero escrituras en `localdev`. Cero Node.

## Veredicto: **GO — Fyne v2.8.3 sigue.** Kill-gate RSS ≤ 300 MiB: **221.2 MiB** (cota activa, ventana abierta, pico total 221.2). Plan B TUI no se activa.

---

## 1. Prerrequisitos de build (medido)

- `pkg-config --exists gl x11 xkbcommon cairo pango gtk+-3.0` → **todos OK**. (El brief preguntaba `xkb`: ese módulo no existe; Fyne pide `xkbcommon`, presente. **Cero paquetes extra necesarios en esta máquina.**)
- `go get fyne.io/fyne/v2@v2.8.3` → resuelto desde proxy.golang.org; pin exacto en `go.mod`. v2.8.3 = `fyne version`: "fyne cli version: v1.7.5 / fyne library version: v2.8.3".
- `go build ./...` + `go vet ./...` → limpios. CGO=1 real: `cmd/hello` abre ventana en :1 y cierra solo (`HELLO_OK`). Sin Wayland nativo (build tag no usado); X11/XWayland funciona.

## 2. RSS bajo carga (cmd/spike, ventana abierta, tabla 200×5 + 4 streams)

Carga: 4 streams × 50 000 líneas ~115 B estilo `kubectl logs`. Objetivo 5 000 l/s/stream; **throughput real medido 3 756–3 758 l/s/stream** (granularidad `time.Sleep` de 200 µs; 200 000 líneas en 53.2 s). El spike termina solo y auto-imprime `METRICS`.

| Modo | idle (ventana, 0 streams) | pico | final | crecimiento |
|---|---|---|---|---|
| **cota 5 000/stream** | 208.7 MiB | **221.2 MiB** | 221.2 MiB | acotado: +12.5 MiB total, asintótico (4×5 000 líneas retenidas) |
| **sin cota** | 216.8 MiB | 249.5 MiB | 249.5 MiB | **+32.7 MiB por 200 k líneas** → ~165 MiB/M líneas, lineal e ilimitado |

- **Kill-gate: PASS.** 221.2 ≤ 300 MiB con holgado 79 MiB.
- Baseline alto (208.7 MiB idle) vs estimación del memo (90–150 MB): el memo era **UNPROVEN**; número real ≈ 210 MiB con tabla+ TextGrid/label + driver GL. Aun así dentro de techo.
- **Por qué existe la cota:** sin ella el RSS crece lineal con cada línea de log (sesión de `skaffold dev` de horas = millones de líneas → GBs). Con cota: memoria retenida constante y "mostrando N de M" sale de `Ring.Total()` (medido: retained=5 000, total=50 000 por stream).
- Regla de render verificada: el widget solo pinta el tail visible (40 líneas/stream, pump 5 Hz); nunca un objeto por línea acumulada.

## 3. Kill de grupo (internal/proc, `ps -eo pid,pgid,comm` literal)

Árbol: `bash -c 'bash -c "sleep; wait" & sleep; wait'` con `SysProcAttr{Setpgid:true}` (≥3 miembros por pgid).

- **HALLAZGO (no obvio): `Signal(os.Interrupt)` a `-pgid` NO mata el árbol entero.** Sobreviven los procesos bash lanzados con `&`: POSIX pone SIGINT/SIGQUIT en **SIG_IGN para jobs de background**, y la disposición se hereda vía exec. Medido: 2 supervivientes de 4 (test `TestSIGINTLeavesBackgroundedChildren` documenta el literal).
- **SIGTERM a `-pgid` sí mata todo el árbol** (0 supervivientes, líder reaped <3 s): `TestTERMKillsWholeTree` verde.
- Consecuencia de diseño (confirma A2 del memo): adapter/proc debe ser **TERM → wait → KILL escalonado**, nunca INT-only. Y el stop de negocio sigue siendo `just off` (F13), la señal solo aborta lecturas.
- **Difiere a S4 (explícito):** la verificación real con `just dev` live no se hizo aquí — colisiona con el escritor activo de `localdev` (PE). Este spike prueba el mecanismo con árboles bash equivalentes a `just → bash -cu → script`.

## 4. Artefactos 2 SO sin Node (medido)

- **linux/amd64**: `fyne package --target linux --source-dir cmd/hello --name localdev-hello` → **`localdev-hello.tar.xz` 16 030 296 B** (binario + desktop + icono; `tar tJf` listado). Requiere `Icon.png` (literal: `Missing application icon at .../Icon.png`) — se generó uno. Nota: `fyne package` linux no emite .deb; ruta deb = `fyne-cross linux` o dpkg-armando en CI.
- **GOOS=darwin GOARCH=arm64 `go build` directo**: **falla** — literal: `imports github.com/go-gl/gl/v2.1/gl: build constraints exclude all Go files` (GL+cgorealistas no cruzan desde Linux). Confirmado: 1 build ≠ 3 SO.
- **fyne-cross darwin (docker-based)**: imagen `fyneio/fyne-cross-images:darwin` **pull OK** en docker; luego fallo literal **`[✗] macOSX SDK path is mandatory`** (y antes: `[✗] appID is mandatory`, resuelto con `-app-id`). Falta: SDK de Command Line Tools for Xcode (descarga con Apple ID; `fyne-cross darwin-sdk-extract` lo procesa). **Único paso no ejecutable en esta máquina sin credencial Apple** — cadena documentada: CLT.dmg → `darwin-sdk-extract` → `fyne-cross darwin -arch arm64 -app-id …`. Alternativa: runner macOS en CI (recomendada en el memo; sin Node).
- Binario spike nativo: 26 MB aprox. dentro del tar (todo el binario Fyne ≈ 16 MB comprimido xz).

## 5. Headless-testabilidad

`go test -race ./internal/...` → **ok** ring + proc (sin display, sin ventana). UI thin por diseño: `cmd/spike` es sonda desechable; la lógica de rings/procesos vive testeable en `internal/`. Fyne no requiere display para `go test` de la lógica.

## Comandos de reproducción

```
go test -race ./internal/...
go build -o spike ./cmd/spike && DISPLAY=:1 ./spike -cap=5000
DISPLAY=:1 ./spike -cap=0            # modo sin cota
go install fyne.io/tools/cmd/fyne@latest && fyne package --target linux --source-dir cmd/hello --name localdev-hello
go install github.com/fyne-io/fyne-cross@latest && fyne-cross darwin -arch arm64 -app-id dev.localdev.hello ./cmd/hello
```

## Riesgos residuales del spike (honestos)

1. Throughput de producer limitado por sleep-granularity (3.76k l/s vs 5k objetivo): no cambia la conclusión (el ring no fue el cuello; el pump UI 5 Hz es el que fija coste de render).
2. idle-RSS 209 MiB consume ~70 % del techo de 300 antes de cargar logs → la política de 3 tails del memo sigue siendo necesaria (9 × kubectl ≈ 230–315 MB fuera de la app).
3. darwin arm64 sin SDK medido end-to-end (requiere Apple ID o runner macOS).
