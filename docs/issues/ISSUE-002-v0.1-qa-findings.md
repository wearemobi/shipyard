---
type: issue
key: ISSUE-002
issue_type: bug
title: Hallazgos de QA v0.1.0 (TESTRUN-001)
project: shipyard
release: v0.1.0
status: resolved
author: carlos
---

# ISSUE-002: Hallazgos de QA v0.1.0 (`TESTRUN-001`)

## Problema

Seguimiento de los hallazgos detectados durante la corrida de aceptación [TESTRUN-001](../qa/TESTRUN-001-v0.1.0.md) sobre `v0.1.0` (`main` @ `d8c2f47`) antes de cortar el release.

## Hallazgos

- **F-01 (`docs/build`, resuelto):** Faltaba documentar cómo compilar/instalar el binario `sy` en [README.md](../../README.md#install), referenciarlo en [QA-SUITE-v0.1.md](../qa/QA-SUITE-v0.1.md#prerrequisitos) (DRY), actualizar el estado de `README.md` y agregar `.gitignore` (`/sy`, `/bin/`, `.shipyard/`, `*.db*`).
- **F-02 (`docs/qa`, resuelto):** `TESTCASE-002` y `TESTCASE-003` estaban marcados como `agentic` aunque son flujos CLI deterministas; se ajustaron a `automated`, manteniendo `TESTCASE-004` como `manual`.

## Resultado esperado

Todos los hallazgos bloqueantes de `TESTRUN-001` resueltos y verificados antes de etiquetar `v0.1.0`.
