<h1><img src="assets/aerodramus.png" width="40" alt=""> Aerodramus</h1>

[![CI](https://github.com/miguelacaceresrios/aerodramus/actions/workflows/ci.yml/badge.svg)](https://github.com/miguelacaceresrios/aerodramus/actions/workflows/ci.yml)

La ventana para revisar los secretos que encontró **apus-guard** en tus repos: contraseñas en un connection string, claves de Azure y similares que estaban a punto de subirse.

![Hallazgos agrupados por repo](docs/ventana.webp)

## Qué hace

- Junta los hallazgos de todos tus repos, con lo crítico y lo pendiente primero.
- Abre el archivo en la línea exacta de VS Code.
- Copia el arreglo sugerido.
- Marca un hallazgo como resuelto o ignorado. Lo ignorado deja de frenar tus subidas.

Nunca muestra el secreto: llega tapado en el log. Tampoco sale nada de tu equipo.

## Usarlo

Necesitas [Collocalia](https://github.com/miguelacaceresrios/collocalia), que trae apus-guard. Es quien revisa tu código y escribe el log que se ve aquí.

```bash
go run .              # abre la ventana
go run . --no-open    # muestra un enlace para abrirlo en el navegador
```

Para compilarlo en Windows sin que abra una consola:

```bash
go build -ldflags "-H=windowsgui" -o aerodramus.exe .
```

En Windows la ventana es nativa (WebView2) y no abre ningún puerto. En Linux y macOS usa el navegador, sobre `127.0.0.1` y con un token por sesión.

## Cómo se relaciona con Collocalia

Nació dentro de Collocalia y ahora es un programa aparte. Los dos comparten un archivo, el log, y nada más: [qué puede cambiar cada uno y cómo evitan pisarse](docs/log.md).

## Pruebas

```bash
go test ./...
```

Cubren diez cambios de estado a la vez, un log dañado o de una versión más nueva, rutas que intentan salir del repo y pedidos que vienen de otro sitio.

## El nombre

*Aerodramus* es un género de vencejos que se orienta en cuevas oscuras por el eco.

## Licencia

[MIT](LICENSE)
