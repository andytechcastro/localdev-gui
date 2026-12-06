# localdev-gui

App de escritorio en Go (Fyne v2.8.3, pin exacto) sobre el estándar
[localdev](../localdev). Es **cliente del contrato CLI**: todo dato entra por
`just contract` / `just doctor` / `just status` / `just logs`; la GUI no habla
a la API de Kubernetes (prohibido `k8s.io/*`, ver `scripts/depcheck.sh`).

## Build / run (Linux)
```
go build ./... && go test -race ./... && ./scripts/depcheck.sh
go run ./cmd/localdev-gui          # --tree apunta al estándar (default ~/Proyectos/DesarrolloDev/localdev)
```

## Qué hace v0.1
- **Proyectos**: descubrimiento desde `just contract` (slots, gateway, registry, kubeconfig).
- **Dashboard**: semáforo doctor SOLO por exit code (rc=0→OK, AVISO→warn, rc≠0→FALLO;
  nunca color ANSI — ley A8/G25 del estándar), nodos/deps/apps/rutas desde `just status`.
- **Servicios**: repos afiliados descubiertos por dump del justfile de cada repo
  (acciones = recetas declaradas no-privadas; `dev` excluida por política v0.1).
  Botones deploy/off/status por repo. Locks: `EXTERNO NO TOCAR` (vivo-ajeno,
  botones deshabilitados) / `reciclado` (stale, pid+start-time) / libre.
- **Logs**: máx **4** streams `just logs <svc>`, ring cota **5 000** líneas (medido S2:
  sin cota +33 MiB/200k líneas), render solo de la ventana visible, stop limpio
  escalonado TERM→KILL por grupo (ley ADR-0001@14c7b77).
- **Consolas (caja de consulta)**: mysql (solo lectura sin confirmación), redis,
  pubsub list — resultado en panel read-only.
- **Forms**: new-project (regex `^[a-z][a-z0-9-]{1,20}$` literal del estándar),
  upgrade-project (--check/--apply), purge/reset-db/down con **confirmación
  escribiendo el nombre** del proyecto.
- **Invariantes duras**: siempre argv (jamás shell), siempre `LOCALDEV_PROJECT`
  (jamás `just use`), CWD absoluto, cero escrituras en `~/.k3d`/`~/.kube/config`,
  cero `os/exec` fuera de `internal/adapter/*` (gate CI).

## Qué NO hace v0.1 (declarado)
- **No gestiona `just dev`** (no PTY, no terminal embebida → v0.2). El stop de
  procesos es siempre vía recetas de negocio (`off`), nunca señal a PID suelto.
- **Sin descarga GCS ni visor GCS**: el estándar no expone receta (`just gcs`);
  saltarse el contrato con port-forward está prohibido. v0.2 requiere acuerdo
  de contrato con el estándar.
- **Sin `just drain`** (destructivo, consume offsets — solo con previsualización
  y doble confirmación, v0.2).
- **Sin reconexión automática de streams**: al EOF del tail la UI marca
  "cerrado — Reintentar" (política etiquetada; backoff automático v0.2).
- **Sin Windows** (decisión del dueño) y **sin firma/notarización macOS**
  (distribución unsigned; cross-build darwin = fyne-cross + SDK o runner macOS).
- **No escribe fuera de `$XDG_CONFIG_HOME/localdev-gui/`** (state mínimo).

## Evidencias
`docs/spike.md` (S2), commits S3 (núcleo+gate), `docs/e2-out.log` y
`/tmp/opencode/gui-shots/*.png` (S4: RSS real, pod-kill, ciclo off/on).
