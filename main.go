// Aerodramus es la ventana para revisar lo que encontró apus-guard: lee el log
// de la máquina y deja abrir cada hallazgo en el editor, copiar el arreglo,
// marcarlo como resuelto o ignorarlo.
package main

import (
	_ "embed"
	"flag"
	"fmt"
	"os"
)

const (
	version     = "1.0.0"
	defaultPort = 7374
	winWidth    = 820
	winHeight   = 780
)

//go:embed ui/index.html
var pageHTML []byte

// Va el .ico, con cada tamaño dibujado aparte: un PNG grande achicado a 16 px
// queda borroso.
//
//go:embed assets/aerodramus.ico
var iconICO []byte

//go:embed assets/aerodramus.png
var iconPNG []byte

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	fs := flag.NewFlagSet("aerodramus", flag.ContinueOnError)
	port := fs.Int("port", defaultPort, "puerto local, cuando se abre en el navegador")
	noOpen := fs.Bool("no-open", false, "no abre la ventana: solo muestra el enlace")
	showVersion := fs.Bool("version", false, "muestra la versión")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 || *port < 0 || *port > 65535 {
		fs.Usage()
		return 2
	}
	if *showVersion {
		fmt.Println("aerodramus", version)
		return 0
	}

	portSet := false
	fs.Visit(func(f *flag.Flag) { portSet = portSet || f.Name == "port" })
	return newUIServer(!hasConsole()).serve(*port, portSet, !*noOpen)
}

func note(s string) { fmt.Fprintln(os.Stderr, s) }

func die(code int, msg string) int {
	note(msg)
	if !hasConsole() {
		alert(msg)
	}
	return code
}
