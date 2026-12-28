# El log que comparten apus-guard y Aerodramus

Son dos programas que escriben el mismo archivo. Esto es lo que ninguno puede cambiar sin el otro.

## Dónde está

| Sistema | Ruta |
| --- | --- |
| Windows | `%LOCALAPPDATA%\apus\guard-log.json` |
| Linux | `$XDG_STATE_HOME/apus/guard-log.json`, o `~/.local/state/apus/guard-log.json` |
| macOS | `~/Library/Application Support/apus/guard-log.json` |

La variable `APUS_LOG` cambia la ruta en los dos.

## Cómo se escribe

1. Se crea `guard-log.json.lock` en exclusiva. Si ya existe, se espera hasta 5 segundos. Un candado de más de 10 segundos se considera abandonado.
2. Se lee, se cambia y se guarda en `guard-log.json.tmp`.
3. Se renombra sobre el original y se borra el candado.

## Quién cambia qué

- **apus-guard** agrega hallazgos, los actualiza y da por resueltos los que ya no encuentra.
- **Aerodramus** solo cambia `status`, `auto` y `changed`.

El valor del secreto nunca está en el archivo: `redacted` y `snippet` van tapados.

## Versiones

`version` es 1. Si apus-guard la sube, Aerodramus se niega a abrir el log hasta actualizarse: guardarlo le borraría los campos que no conoce. `testdata/guard-log.json` lo escribió apus-guard, y una prueba comprueba que leerlo y volver a guardarlo no pierde nada.
