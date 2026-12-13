---
type: issue
key: ISSUE-001
issue_type: feature
title: SDD Core, SQLite Store y CLI
project: shipyard
release: v0.1.0
status: open
author: carlos
---

# ISSUE-001: SDD Core, SQLite Store y CLI

## Problema

El documento de diseño [SHIPYARD.md](../../SHIPYARD.md) define el *qué* y *por qué* de `sy`, pero todavía no existen los contratos técnicos (esquema SQLite, interfaces Go, servicios de dominio, comandos CLI y DoD verificable) para que un desarrollador o agente pueda implementar `v0.1.0` en PRs atómicos sin improvisar arquitectura.

## Resultado esperado

Contar con el binario local-first `sy` (`v0.1.0`) sobre SQLite capaz de gestionar `Project`, `Issue`, `Spec` (con cuerpos versionados en `contents`), `Task` (con `claim`/`release` y `external_ref`), `Sprint`, `Board`, cola de revisión (`sy review`), búsqueda (`sy search`) y `activity_log`, con salida humana y `--json`.
