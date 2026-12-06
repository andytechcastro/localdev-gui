# CHANGELOG localdev-gui

## v0.1 (S4, 2026-12-06)
- UI Fyne v2.8.3: dashboard semáforo (rc-only), servicios con badges de lock
  (externo-no-tocar / reciclado), logs ≤4 streams ring 5000, caja de consulta
  mysql/redis/pubsub, forms new-project/upgrade/destructivos con confirm textual.
- usecase: status parser, services discovery derivado de dump por repo,
  palette = contract (no declarada = oculta).
- cmd/e2e: harness de evidencia (RSS real + ciclo off/on).
- Gates: depcheck (os/exec solo adapters, anti k8s.io, capas hexagonales) verde.

## S3 (2026-12-06)
- Núcleo hexagonal: domain/port/usecase + adapters stdcli (argv-only,
  LOCALDEV_PROJECT duro), contract (probe + fallback dump), locker
  (stale-safe pid+lstart), proc (grupo + TERM→wait→KILL; trampa SIG_IGN
  como test permanente). Fixtures contract reales con hash; tests de
  inyección por port; ley señales ADR-0001@14c7b77 integrada.

## S2 (2026-12-05)
- Spike Fyne: RSS 221 MiB con cota (kill-gate ≤300 PASS), veredicto GO,
  empaquetado linux tar.xz, fyne-cross darwin documentado (SDK pendiente).

## S5 fix-round (2026-12-06)
- Ring sin ANSI (SEC1): Clean() en el bombeo + test CSI/OSC52.
- Flag-injection (SEC2): medido que just 1.59 NO tiene separador fiable (`--`
  consumido por el parser; un arg tipo x`--` desplaza posicion) -> rechazo por
  nombre de arg en Streams.Tail / ValidateArgs / RunServiceAction.
- Traversal (D3): ValidProjectName (regex estandar + / \\ .. ~) en usecase Y
  validator de form; upgrade-project modo solo enum --check/--apply.
- README: honestidad ANSI/kubeconfig (hijos del estandar escriben, F11).
