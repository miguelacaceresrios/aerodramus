//go:build windows

package main

import (
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// En Windows la ventana es nativa: Wails sobre WebView2, que viene con
// Windows 10 y 11. La página es la misma que en el navegador y le habla
// al programa por el mismo mux, pero adentro del proceso: no hay puerto abierto.
//
// AERODRAMUS_BROWSER=1 vuelve a la ventana del navegador (para comparar o si
// WebView2 falla en alguna máquina).
func nativeWindow() bool { return os.Getenv("AERODRAMUS_BROWSER") == "" }

// externalLinks hace que un enlace a otro sitio se abra en el navegador de
// siempre y no adentro de la ventana, que es de Aerodramus y nada más.
const externalLinks = `
document.addEventListener("click", (e) => {
	const a = e.target.closest && e.target.closest("a[href]");
	if (!a || a.origin === location.origin) return;
	e.preventDefault();
	fetch("/api/open-url", { method: "POST", headers: { "X-Aerodramus": "1", "Content-Type": "application/json" }, body: JSON.stringify({ url: a.href }) });
}, true);`

func (s *uiServer) runNative(h http.Handler) int {
	var win *application.WebviewWindow
	app := application.New(application.Options{
		Name:   "Aerodramus",
		Icon:   iconPNG,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Assets: application.AssetOptions{Handler: h, DisableLogging: true},
		Windows: application.WindowsOptions{
			// Los datos de WebView2 junto al
			// log, y no en una carpeta suelta.
			WebviewUserDataPath: filepath.Join(filepath.Dir(ledgerPath()), "webview", "aerodramus"),
		},
		// Abrirlo dos veces trae al frente la ventana que ya está.
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "io.github.miguelacaceresrios.aerodramus",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				if win != nil {
					win.Restore()
					win.Show()
					win.Focus()
				}
			},
		},
	})
	win = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "Aerodramus",
		Width:            winWidth,
		Height:           winHeight,
		MinWidth:         560,
		MinHeight:        480,
		URL:              "/",
		JS:               externalLinks,
		BackgroundColour: application.NewRGB(11, 13, 18),
		InitialPosition:  application.WindowCentered,
	})
	if err := app.Run(); err != nil {
		return die(1, "no pude abrir la ventana: "+err.Error()+"\nProbá con AERODRAMUS_BROWSER=1 para usar el navegador.")
	}
	return 0
}
