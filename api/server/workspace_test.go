package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func putWorkspace(h http.Handler, body, contentType string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("PUT", "/api/workspace", strings.NewReader(body))
	r.Host = "127.0.0.1:8080"
	if contentType != "" {
		r.Header.Set("Content-Type", contentType)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

const goodWorkspace = `{"format":"xkl.workspace/1","name":"Workspace","columns":"2","active":0,"cards":[{"recording":"a.wav","view_start":0,"samples_per_pixel":4,"tracks":["spectrogram"]}]}`

func withWorkspaces(t *testing.T) (string, *Server) {
	t.Helper()
	_, srv := bareSetup(t)
	dir := filepath.Join(t.TempDir(), "workspaces")
	srv.WithWorkspaces(dir)
	return dir, srv
}

func TestTheWorkspaceIsKeptAndGivenBack(t *testing.T) {
	dir, srv := withWorkspaces(t)
	h := srv.Routes()
	var first struct {
		Enabled   bool            `json:"enabled"`
		Workspace json.RawMessage `json:"workspace"`
	}
	if w := hit(h, "GET", "/api/workspace", nil); w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &first) != nil || !first.Enabled || string(first.Workspace) != "null" {
		t.Fatalf("before any: %d %s", w.Code, w.Body.String())
	}
	if w := putWorkspace(h, goodWorkspace, "application/json"); w.Code != 204 {
		t.Fatalf("put: %d %s", w.Code, w.Body.String())
	}
	w := hit(h, "GET", "/api/workspace", nil)
	var got struct {
		Workspace struct {
			Name    string `json:"name"`
			Columns string `json:"columns"`
			Cards   []struct {
				Recording string   `json:"recording"`
				Tracks    []string `json:"tracks"`
			} `json:"cards"`
		} `json:"workspace"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || got.Workspace.Name != "Workspace" || got.Workspace.Columns != "2" || len(got.Workspace.Cards) != 1 || got.Workspace.Cards[0].Recording != "a.wav" || got.Workspace.Cards[0].Tracks[0] != "spectrogram" {
		t.Fatalf("after: %s", w.Body.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "Workspace.json")); err != nil {
		t.Fatal(err)
	}
}

func TestAWorkspaceThatIsNotOneIsRefusedAndKeepsWhatWasThere(t *testing.T) {
	dir, srv := withWorkspaces(t)
	h := srv.Routes()
	putWorkspace(h, goodWorkspace, "application/json")
	for what, body := range map[string]string{
		"not json":         `workspace`,
		"another format":   strings.Replace(goodWorkspace, "xkl.workspace/1", "x/1", 1),
		"a path as a name": strings.Replace(goodWorkspace, `"Workspace"`, `"../x"`, 1),
		"an unknown key":   strings.Replace(goodWorkspace, `"columns"`, `"extra":1,"columns"`, 1),
		"too many views":   `{"format":"xkl.workspace/1","name":"W","columns":"auto","active":0,"cards":[` + strings.Repeat(`{"recording":"a","view_start":0,"samples_per_pixel":0,"tracks":[]},`, 12) + `{"recording":"a","view_start":0,"samples_per_pixel":0,"tracks":[]}]}`,
	} {
		if w := putWorkspace(h, body, "application/json"); w.Code != 400 {
			t.Errorf("%s: %d", what, w.Code)
		}
	}
	if w := putWorkspace(h, goodWorkspace, "text/plain"); w.Code != 415 {
		t.Errorf("a form: %d", w.Code)
	}
	if w := putWorkspace(h, strings.Repeat(" ", 300<<10)+goodWorkspace, "application/json"); w.Code != 413 {
		t.Errorf("too large: %d", w.Code)
	}
	if es, _ := os.ReadDir(dir); len(es) != 2 {
		t.Errorf("the folder holds %d entries", len(es))
	}
	b, _ := os.ReadFile(filepath.Join(dir, "Workspace.json"))
	if !strings.Contains(string(b), `"a.wav"`) {
		t.Errorf("the kept one was changed: %s", b)
	}
}

func TestWithNoFolderNothingIsKeptAndTheReadingSaysSo(t *testing.T) {
	_, srv := bareSetup(t)
	h := srv.Routes()
	w := hit(h, "GET", "/api/workspace", nil)
	var got struct {
		Enabled   bool `json:"enabled"`
		Workspace any  `json:"workspace"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil || got.Enabled || got.Workspace != nil {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	if w := putWorkspace(h, goodWorkspace, "application/json"); w.Code != 501 {
		t.Fatalf("put: %d", w.Code)
	}
}

func TestAWorkspaceFileThatIsBrokenIsAnErrorTheNextSaveMends(t *testing.T) {
	dir, srv := withWorkspaces(t)
	h := srv.Routes()
	putWorkspace(h, goodWorkspace, "application/json")
	_ = os.WriteFile(filepath.Join(dir, "Workspace.json"), []byte("{broken"), 0o600)
	if w := hit(h, "GET", "/api/workspace", nil); w.Code != 500 || !strings.Contains(w.Body.String(), "Workspace.json") {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	if w := putWorkspace(h, goodWorkspace, "application/json"); w.Code != 204 {
		t.Fatalf("put: %d", w.Code)
	}
	if w := hit(h, "GET", "/api/workspace", nil); w.Code != 200 {
		t.Fatalf("after: %d", w.Code)
	}
}
