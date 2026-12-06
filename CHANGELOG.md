# CHANGELOG localdev-gui

## [Unreleased] — camino v0.1.1-gui

### SEGURIDAD DE USO (P0, destacado)
- **Guard destructivo por servicio a nivel DOMINIO**: RunServiceAction exigía
  solo "receta declarada" (usecase/services.go) — el botón `off/purge` de
  Servicios ejecutaba sin confirmación. Accidente real: el dueño disparó un
  destructivo desde Servicios y borró demo-dev (recuperado). Fix: Classify
  única fuente (usecase), NeedsTypedConfirm, RunServiceAction rechaza con
  ErrConfirmRequired sin token AUNQUE la UI lo intente; test permanente
  (s4c_test.go + s4c_ui_test.go: tap destructivo/mutación → calls==0).
- **Ruling C.1-ii**: receta no listada = destructiva por default (fail-safe).

### UX S4c (memo ux-s4c.md)
- Patrón visual destructivo 5 canales (⚠ + icono delete + Danger + franja
  separada por Separator + typedConfirm), clases lectura/mutación/destructiva
  mapeadas por Classify en Services y Forms.
- D5: estado "no existe" → botón 'just up' accionable (domain.Hint, parseo en
  usecase/status.go).
- D3: banner corto ('■ demo · doctor AVISO') + Card Doctor segmentada
  (RichTextStyle.ColorName Error/Warning) con ver-detalle.
- D2: TextGrid del dashboard con container.NewScroll; una línea por Unknown.
- D1: ventana default 1560×960 + persistencia TAMAÑO vía Preferences
  (API real Float()/SetFloat — el memo citó GetFloat, no existe; POSICIÓN sin
  API pública en v2.8.3 → la pone el WM, ruling Commander).
- Recortes memo aplicados: fuera auto-checkbox/autoLoop y botón debug
  "ver palette". NO-hecho (declarado): resumen deps/nodos en una línea.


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

## S4b polish (2026-12-06)
- P0: LoadProjects async (probe en goroutine + mutaciones via fyne.Do) — antes bloqueaba la
  bomba de frames: ventana ANR/negra (capturas S4 invalidas, md5 identico).
- theme.go: fyne.Theme oscura por tokens A/B/C (12 constantes c/variante);
  todo caso no listado delega a DefaultTheme (mata marcos blancos). Verificado
  en 2.8.3: NO existen ColorNamePanel/SizeNameSelectableRadius -> fallbacks.
- tint: TextGrid rows con CustomTextGridStyle{TextStyle{Monospace},FGColor}
  (API real medida: sin SetRows; TextGridRow.Cells+Style); ERROR/WARN/ready
  tintados por segmento; monospace embebida DejaVu del theme.
- rejerarquia: barra estado icono+texto (nunca color solo); acciones 3 filas
  (up High+NewConfirm / utilidades Low / purge-reset-db-down Danger con nombre
  escrito). Switch test-only LOCALDEV_GUI_THEME=a|b|c (documentado).
- refutacion rc D4 (micro previo, sin fix nuestro): grep CERO_PIPES en cmd+
  internal; rc = ExitError.ExitCode() tras Wait real (stdcli.go:102-115) con
  test permanente rc=1 (false). Mecanismo D4 = shell del consumidor:
  zsh `awk..exit1 | tail` -> $?=0 vs pipestatus[1]=1 (literal capturado).
- capturas V2 (grim :1): v2-a/b/c.png md5 distintos, 41k-131k colores, RSS
  228-234 MiB con 4 streams.

## S5 regate N1/N2 (2026-12-06)
- N1: rc=2 "DEGENERADO" (v0.1.5 contract.sh) ya NO cae a template: error etiquetado
  propagado (antes: palette fantasma medida root=1/meta=0 exit 0). rc=3 = error
  de herramienta; pre-v0.1.4 ("does not contain recipe") = fallback CON aviso
  visible (domain.Contrato.Warnings, impreso por probe). Tests permanentes:
  sin-fallback-calls==1, rc3, warning-en-fallback.
- N2: shot sin GUI_SHOTS usaba "/dashboard.png" (SHOT_ERR QA) -> shotPath() con
  default /tmp/opencode/gui-shots + MkdirAll; verificado SHOT_OK sin env.

## [0.1.0-gui] — 2026-12-06
- Release 2-OS (CI ubuntu-24.04 + macos-14, sin Node), artefactos + sha256.
- Tema B único (switch A/C y env test-only eliminados; Tokens 12-const conservado).
- ADR-0002 Accepted con números medidos (RSS 221.2 spike / 221.6–230.2 e2e, streams 4×3.8k l/s, ring 5000, kill-árbol 0 supervivientes).
- MIT (copyright-style del estándar).
