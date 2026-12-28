package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// logDePrueba escribe un log como lo escribe apus-guard y apunta el programa a él.
func logDePrueba(t *testing.T, contenido string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "guard-log.json")
	t.Setenv("APUS_LOG", path)
	if contenido != "" {
		if err := os.WriteFile(path, []byte(contenido), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func hallazgo(repo, id, status string) *Entry {
	return &Entry{Repo: repo, ID: id, Fingerprint: "f" + id, Rule: "sql-password", Severity: sevCritical,
		File: "app.json", Line: 3, Title: "Contraseña", Redacted: "Pa…rd", Snippet: "Password=…", Fix: "usá secretos",
		Status: status, FirstSeen: now(), LastSeen: now(), Changed: now()}
}

func guardar(t *testing.T, entries ...*Entry) {
	t.Helper()
	if err := withLedger(func(l *ledgerFile) bool { l.Entries = entries; return true }); err != nil {
		t.Fatal(err)
	}
}

// ventana hace pedidos como los hace la ventana nativa.
func ventana(t *testing.T, method, path, body string, header map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	s := newUIServer(false)
	s.native = true
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Host = "wails.localhost"
	for k, v := range header {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	s.mux().ServeHTTP(w, r)
	return w
}

var propio = map[string]string{"X-Aerodramus": "1", "Origin": "http://wails.localhost"}

// El archivo de testdata es del formato que escribe apus-guard: si alguno de
// los dos programas lo cambia, esto avisa.
func TestLeeElFormatoDeApusGuard(t *testing.T) {
	data, err := os.ReadFile("testdata/guard-log.json")
	if err != nil {
		t.Fatal(err)
	}
	logDePrueba(t, string(data))
	l, err := loadLedger()
	if err != nil {
		t.Fatal(err)
	}
	var original, leido any
	json.Unmarshal(data, &original)
	vuelta, _ := json.Marshal(l)
	json.Unmarshal(vuelta, &leido)
	a, _ := json.Marshal(original)
	b, _ := json.Marshal(leido)
	if string(a) != string(b) {
		t.Fatalf("se pierde algo al leer y volver a escribir:\n%s\n%s", a, b)
	}
}

func TestNoPisaUnLogQueNoEntiende(t *testing.T) {
	for nombre, contenido := range map[string]string{
		"dañado":    `{"version": 1, "entries": [`,
		"más nuevo": `{"version": 2, "entries": [], "nuevo": true}`,
	} {
		t.Run(nombre, func(t *testing.T) {
			path := logDePrueba(t, contenido)
			_, err := setStatus("/repo", "a", statusIgnored)
			if err == nil {
				t.Fatal("debería fallar")
			}
			if nombre == "más nuevo" && !errors.Is(err, errNewerLog) {
				t.Fatalf("otro error: %v", err)
			}
			if data, _ := os.ReadFile(path); string(data) != contenido {
				t.Fatalf("cambió el archivo: %s", data)
			}
		})
	}
}

func TestSinLogNoHayHallazgosNiError(t *testing.T) {
	logDePrueba(t, "")
	w := ventana(t, "GET", "/api/findings", "", propio)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"repos":[]`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

func TestCambiosALaVezNoSePisan(t *testing.T) {
	logDePrueba(t, "")
	var entries []*Entry
	ids := strings.Split("abcdefghij", "")
	for _, id := range ids {
		entries = append(entries, hallazgo("/repo", id, statusPending))
	}
	guardar(t, entries...)

	var wg sync.WaitGroup
	for _, id := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := setStatus("/repo", id, statusIgnored); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()

	l, err := loadLedger()
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range l.Entries {
		if e.Status != statusIgnored {
			t.Errorf("se perdió el cambio de %s", e.ID)
		}
	}
}

func TestAgrupaPorRepoConLoPendientePrimero(t *testing.T) {
	logDePrueba(t, "")
	guardar(t, hallazgo("/b", "1", statusResolved), hallazgo("/a", "2", statusIgnored), hallazgo("/b", "3", statusPending))

	var res struct {
		Repos []struct {
			Name    string
			Entries []Entry
		}
		Counts map[string]int
	}
	if err := json.Unmarshal(ventana(t, "GET", "/api/findings", "", propio).Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if len(res.Repos) != 2 || res.Repos[0].Name != "a" || res.Repos[1].Entries[0].ID != "3" {
		t.Fatalf("orden inesperado: %+v", res.Repos)
	}
	if res.Counts[statusPending] != 1 {
		t.Fatalf("cuenta: %v", res.Counts)
	}
}

func TestNoAbreArchivosFueraDelRepo(t *testing.T) {
	dir := t.TempDir()
	repo := filepath.Join(dir, "repo")
	os.Mkdir(repo, 0o700)
	os.WriteFile(filepath.Join(dir, "afuera.txt"), nil, 0o600)
	os.WriteFile(filepath.Join(repo, "adentro.txt"), nil, 0o600)

	for file, permitido := range map[string]bool{"adentro.txt": true, "../afuera.txt": false, "../repo/../afuera.txt": false, "no-esta.txt": false} {
		if _, err := entryPath(&Entry{Repo: repo, File: file}); (err == nil) != permitido {
			t.Errorf("%s: %v", file, err)
		}
	}
}

func TestLaVentanaSoloSeAtiendeASiMisma(t *testing.T) {
	logDePrueba(t, "")
	casos := []struct {
		nombre string
		header map[string]string
		want   int
	}{
		{"propia", propio, http.StatusOK},
		{"sin la cabecera", map[string]string{"Origin": "http://wails.localhost"}, http.StatusForbidden},
		{"otro sitio", map[string]string{"X-Aerodramus": "1", "Origin": "https://evil.example"}, http.StatusForbidden},
	}
	for _, c := range casos {
		if w := ventana(t, "GET", "/api/findings", "", c.header); w.Code != c.want {
			t.Errorf("%s: %d", c.nombre, w.Code)
		}
	}
	for _, u := range []string{"file:///C:/Windows/System32/calc.exe", "javascript:alert(1)", "https://"} {
		if w := ventana(t, "POST", "/api/open-url", `{"url":"`+u+`"}`, propio); w.Code != http.StatusBadRequest {
			t.Errorf("%s: %d", u, w.Code)
		}
	}
}

func TestEnElNavegadorPideElToken(t *testing.T) {
	logDePrueba(t, "")
	s := newUIServer(false)
	s.host, s.cookie = "127.0.0.1:7374", "aerodramus_7374"
	pedir := func(cookie string) int {
		r := httptest.NewRequest("GET", "/api/findings", nil)
		r.Host = s.host
		r.Header.Set("X-Aerodramus", "1")
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: s.cookie, Value: cookie})
		}
		w := httptest.NewRecorder()
		s.mux().ServeHTTP(w, r)
		return w.Code
	}
	if c := pedir(""); c != http.StatusForbidden {
		t.Errorf("sin token: %d", c)
	}
	if c := pedir(s.token); c != http.StatusOK {
		t.Errorf("con token: %d", c)
	}
}
