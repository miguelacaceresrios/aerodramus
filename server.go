package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"time"
)

// uiServer es una ventana local: una página servida en 127.0.0.1 que solo
// atiende a sí misma.
type uiServer struct {
	// native: la ventana es de Wails y le habla al programa sin pasar por la red.
	// No hay puerto abierto, así que tampoco hace falta el token.
	native   bool
	token    string
	host     string // "127.0.0.1:puerto": lo único que se acepta en la cabecera Host
	cookie   string // una por puerto: las cookies no distinguen puertos
	autoQuit bool   // apagarse cuando se cierra la ventana (atajo de escritorio)

	mu       sync.Mutex
	lastSeen time.Time // último pedido de la página
	byeAt    time.Time // aviso de "me cierro" que mandó la página
}

func newUIServer(autoQuit bool) *uiServer {
	return &uiServer{token: randomToken(), autoQuit: autoQuit, lastSeen: time.Now()}
}

// serve abre el puerto (o uno libre si está ocupado y no lo pidieron), abre la
// ventana y atiende hasta que se cierre.
func (s *uiServer) serve(port int, portSet, open bool) int {
	// Con ventana y donde se puede, la ventana es nativa (Wails sobre WebView2):
	// sin consola, sin depender del navegador y sin puerto abierto. Si no, o
	// con --no-open (para abrirla en un navegador), la de siempre.
	if open && nativeWindow() {
		s.native = true
		s.autoQuit = false // la ventana nativa cierra el programa al cerrarse
		return s.runNative(s.mux())
	}
	ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil && !portSet {
		// El puerto de siempre está ocupado (¿otra ventana abierta?): uno libre.
		ln, err = net.Listen("tcp", "127.0.0.1:0")
	}
	if err != nil {
		return die(1, "no pude abrir el puerto "+strconv.Itoa(port)+": "+err.Error()+" (probá con otro: --port 7400)")
	}
	addr := ln.Addr().(*net.TCPAddr)
	s.host = fmt.Sprintf("127.0.0.1:%d", addr.Port)
	s.cookie = fmt.Sprintf("aerodramus_%d", addr.Port)
	url := "http://" + s.host + "/?t=" + s.token

	note("Aerodramus escuchando en http://" + s.host)
	if s.autoQuit {
		note("se apaga solo al cerrar la ventana")
		go s.watchdog()
	} else {
		note("cortá con Ctrl+C")
	}
	if open {
		openBrowser(url)
	} else {
		note(url)
	}

	if err := http.Serve(ln, s.mux()); err != nil {
		return die(1, "el servidor se cayó: "+err.Error())
	}
	return 0
}

func (s *uiServer) mux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.index)
	mux.HandleFunc("/favicon.ico", s.icon)
	mux.HandleFunc("/api/bye", s.bye)
	mux.HandleFunc("/api/ping", s.guard(s.apiPing))
	mux.HandleFunc("/api/open-url", s.guard(s.apiOpenURL))
	mux.HandleFunc("/api/findings", s.guard(s.apiFindings))
	mux.HandleFunc("/api/status", s.guard(s.apiStatus))
	mux.HandleFunc("/api/open", s.guard(s.apiOpen))
	return mux
}

func randomToken() string {
	b := make([]byte, 16)
	rand.Read(b) // desde Go 1.24 no falla: si no hay azar, corta el programa
	return hex.EncodeToString(b)
}

// seen anota que la página sigue del otro lado.
func (s *uiServer) seen() {
	s.mu.Lock()
	s.lastSeen = time.Now()
	s.mu.Unlock()
}

// watchdog es la red de seguridad del modo --quit-on-close: si la ventana se
// fue sin avisar (o se colgó el navegador), no queda corriendo para siempre.
func (s *uiServer) watchdog() {
	for range time.Tick(30 * time.Second) {
		s.mu.Lock()
		quiet := time.Since(s.lastSeen)
		s.mu.Unlock()
		if quiet > 5*time.Minute {
			os.Exit(0)
		}
	}
}

// allowed dice si el pedido viene de la propia página: el Host exacto y la
// cookie con el token.
func (s *uiServer) allowed(r *http.Request) bool {
	if s.native {
		// Sin puerto, solo la ventana llega hasta acá. Igual, si el pedido viene
		// de una página de otro origen (un sitio abierto adentro), no pasa.
		o := r.Header.Get("Origin")
		if o == "" || o == "null" {
			return true
		}
		u, err := url.Parse(o)
		return err == nil && u.Host == r.Host
	}
	c, err := r.Cookie(s.cookie)
	return err == nil && c.Value == s.token && r.Host == s.host
}

// bye lo llama la página cuando se cierra. Esperamos unos segundos por si fue
// una recarga: si vuelve a pedir algo, nos quedamos.
func (s *uiServer) bye(w http.ResponseWriter, r *http.Request) {
	if !s.allowed(r) {
		http.Error(w, "sin permiso", http.StatusForbidden)
		return
	}
	w.WriteHeader(http.StatusNoContent)
	if !s.autoQuit {
		return
	}
	s.mu.Lock()
	s.byeAt = time.Now()
	s.mu.Unlock()
	go func() {
		time.Sleep(4 * time.Second)
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.lastSeen.After(s.byeAt) {
			return // era una recarga: la página volvió
		}
		os.Exit(0)
	}()
}

// index entrega la página. El enlace que abre la ventana trae el token; a
// partir de ahí vive en una cookie, así que recargar la página sigue andando.
func (s *uiServer) index(w http.ResponseWriter, r *http.Request) {
	if !s.native && r.Host != s.host {
		http.Error(w, "sin permiso", http.StatusForbidden)
		return
	}
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	if r.URL.Query().Get("t") == s.token {
		http.SetCookie(w, &http.Cookie{
			Name: s.cookie, Value: s.token, Path: "/",
			HttpOnly: true, SameSite: http.SameSiteStrictMode,
		})
		http.Redirect(w, r, r.URL.Path, http.StatusFound)
		return
	}
	if !s.allowed(r) {
		http.Error(w, "esta ventana perdió el permiso: cerrala y volvé a abrir Aerodramus", http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(pageHTML)
}

// icon no pide el token: es una imagen pública, y el navegador la pide también
// para la barra de tareas, a veces sin la cookie.
func (s *uiServer) icon(w http.ResponseWriter, r *http.Request) {
	if !s.native && r.Host != s.host {
		http.Error(w, "sin permiso", http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "image/x-icon")
	w.Header().Set("Cache-Control", "no-cache")
	w.Write(iconICO)
}

// guard deja pasar sólo a la propia página: cookie del token, una cabecera que
// un sitio ajeno no puede mandar sin que el navegador pida permiso antes, y el
// Host exacto (así un dominio que resuelva a 127.0.0.1 tampoco entra).
func (s *uiServer) guard(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.allowed(r) || r.Header.Get("X-Aerodramus") == "" {
			http.Error(w, "sin permiso", http.StatusForbidden)
			return
		}
		s.seen()
		h(w, r)
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func badRequest(w http.ResponseWriter, msg string) {
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": msg})
}

// apiPing lo manda la página cada tanto: mientras la ventana esté abierta,
// el modo --quit-on-close no apaga nada.
func (s *uiServer) apiPing(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if r.Method != http.MethodPost {
		http.Error(w, "solo POST", http.StatusMethodNotAllowed)
		return false
	}
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		badRequest(w, "no entendí el pedido: "+err.Error())
		return false
	}
	return true
}

// apiOpenURL abre un enlace en el navegador de siempre: en la ventana nativa, un
// enlace a GitHub no tiene que abrirse adentro. Solo http y https.
func (s *uiServer) apiOpenURL(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL string `json:"url"`
	}
	if !decode(w, r, &req) {
		return
	}
	u, err := url.Parse(req.URL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		badRequest(w, "solo se abren enlaces http o https")
		return
	}
	if err := openInBrowser(u.String()); err != nil {
		badRequest(w, "no pude abrir el navegador: "+err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// openBrowser abre la página como ventana de aplicación si encuentra un navegador
// basado en Chromium; si no, en el navegador por defecto.
func openBrowser(url string) {
	appArg := "--app=" + url
	var candidates []string
	switch runtime.GOOS {
	case "windows":
		pf := os.Getenv("ProgramFiles")
		pf86 := os.Getenv("ProgramFiles(x86)")
		local := os.Getenv("LOCALAPPDATA")
		candidates = []string{
			filepath.Join(pf86, `Microsoft\Edge\Application\msedge.exe`),
			filepath.Join(pf, `Microsoft\Edge\Application\msedge.exe`),
			filepath.Join(pf, `Google\Chrome\Application\chrome.exe`),
			filepath.Join(pf86, `Google\Chrome\Application\chrome.exe`),
			filepath.Join(local, `Google\Chrome\Application\chrome.exe`),
		}
	case "darwin":
		candidates = nil
	default:
		candidates = []string{"google-chrome", "chromium", "chromium-browser", "brave-browser", "microsoft-edge"}
	}

	for _, c := range candidates {
		path := c
		if !filepath.IsAbs(c) {
			p, err := exec.LookPath(c)
			if err != nil {
				continue
			}
			path = p
		} else if _, err := os.Stat(path); err != nil {
			continue
		}
		if err := exec.Command(path, appArg, "--new-window", "--window-size="+strconv.Itoa(winWidth)+","+strconv.Itoa(winHeight)).Start(); err == nil {
			return
		}
	}

	if err := openInBrowser(url); err != nil {
		note("abrí esto a mano: " + url)
	}
}

// openInBrowser abre url con el navegador predeterminado del sistema.
func openInBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start()
}
