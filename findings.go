package main

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// repoFindings es un repo con sus hallazgos, para la página.
type repoFindings struct {
	Path    string   `json:"path"`
	Name    string   `json:"name"`
	Remote  string   `json:"remote,omitempty"`
	Exists  bool     `json:"exists"`
	Entries []*Entry `json:"entries"`
}

func (s *uiServer) apiFindings(w http.ResponseWriter, r *http.Request) {
	l, err := loadLedger()
	if err != nil {
		badRequest(w, "no pude leer el log de apus-guard: "+err.Error())
		return
	}
	var repos []*repoFindings
	counts := map[string]int{statusPending: 0, statusResolved: 0, statusIgnored: 0}
	for _, e := range sortedEntries(l.Entries) {
		counts[e.Status]++
		n := len(repos)
		if n == 0 || !sameRepo(repos[n-1].Path, e.Repo) {
			_, err := os.Stat(e.Repo)
			repos = append(repos, &repoFindings{Path: e.Repo, Name: filepath.Base(e.Repo), Exists: err == nil})
			n++
		}
		if e.Remote != "" {
			repos[n-1].Remote = e.Remote
		}
		repos[n-1].Entries = append(repos[n-1].Entries, e)
	}
	if repos == nil {
		repos = []*repoFindings{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"repos": repos, "counts": counts, "log": ledgerPath()})
}

type findingRequest struct {
	Repo   string `json:"repo"`
	ID     string `json:"id"`
	Status string `json:"status"`
}

func (s *uiServer) apiStatus(w http.ResponseWriter, r *http.Request) {
	var req findingRequest
	if !decode(w, r, &req) {
		return
	}
	e, err := setStatus(req.Repo, req.ID, req.Status)
	if err != nil {
		badRequest(w, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, e)
}

func (s *uiServer) apiOpen(w http.ResponseWriter, r *http.Request) {
	var req findingRequest
	if !decode(w, r, &req) {
		return
	}
	l, err := loadLedger()
	if err != nil {
		badRequest(w, err.Error())
		return
	}
	for _, e := range l.Entries {
		if e.ID != req.ID || !sameRepo(e.Repo, req.Repo) {
			continue
		}
		path, err := entryPath(e)
		if err != nil {
			badRequest(w, err.Error())
			return
		}
		how, err := openAt(path, e.Line)
		if err != nil {
			badRequest(w, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"how": how})
		return
	}
	badRequest(w, "ese hallazgo ya no está en el log")
}

// entryPath arma la ruta del archivo de un hallazgo, sin dejar que salga del
// repo (el log es un archivo: no se confía en que nadie lo haya tocado).
func entryPath(e *Entry) (string, error) {
	repo := filepath.Clean(e.Repo)
	path := filepath.Join(repo, filepath.FromSlash(e.File))
	rel, err := filepath.Rel(repo, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(e.File) {
		return "", errors.New("la ruta del hallazgo sale del repo: no la abro")
	}
	if _, err := os.Stat(path); err != nil {
		return "", fmt.Errorf("el archivo ya no está: %s", filepath.ToSlash(e.File))
	}
	return path, nil
}

// openAt abre un archivo en una línea. Con VS Code va a la línea exacta; si
// no está, se abre con el programa de siempre.
func openAt(path string, line int) (string, error) {
	for _, c := range codeBinaries() {
		cmd := exec.Command(c, "--goto", fmt.Sprintf("%s:%d", path, line))
		noConsole(cmd)
		if cmd.Start() == nil {
			go cmd.Wait()
			return fmt.Sprintf("se abrió en VS Code, en la línea %d", line), nil
		}
	}

	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", path)
	case "darwin":
		cmd = exec.Command("open", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	noConsole(cmd)
	if err := cmd.Start(); err != nil {
		return "", errors.New("no pude abrir el archivo: " + err.Error())
	}
	go cmd.Wait()
	return fmt.Sprintf("se abrió con el programa predeterminado: andá a la línea %d", line), nil
}

// codeBinaries son los VS Code instalados que existen, del más probable al
// menos.
func codeBinaries() []string {
	var candidates []string
	if runtime.GOOS == "windows" {
		candidates = append(candidates,
			filepath.Join(os.Getenv("LOCALAPPDATA"), `Programs\Microsoft VS Code\Code.exe`),
			filepath.Join(os.Getenv("ProgramFiles"), `Microsoft VS Code\Code.exe`))
	}
	if p, err := exec.LookPath("code"); err == nil {
		candidates = append(candidates, p)
	}
	var out []string
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			out = append(out, c)
		}
	}
	return out
}
