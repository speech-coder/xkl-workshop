package server

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func envOf(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestTheEditorIsMxklabEditorThenVisualThenEditorThenTheSystems(t *testing.T) {
	cases := []struct {
		env   map[string]string
		goos  string
		argv  []string
		named string
	}{
		{map[string]string{"MXKLAB_EDITOR": "code -w", "VISUAL": "v", "EDITOR": "e"}, "linux", []string{"code", "-w"}, "MXKLAB_EDITOR"},
		{map[string]string{"MXKLAB_EDITOR": "  ", "VISUAL": "v", "EDITOR": "e"}, "linux", []string{"v"}, "VISUAL"},
		{map[string]string{"EDITOR": "e"}, "linux", []string{"e"}, "EDITOR"},
		{nil, "linux", []string{"xdg-open"}, ""},
		{nil, "darwin", []string{"open"}, ""},
		{nil, "windows", []string{"rundll32", "url.dll,FileProtocolHandler"}, ""},
	}
	for i, c := range cases {
		argv, named := editorCommand(envOf(c.env), c.goos)
		if !reflect.DeepEqual(argv, c.argv) || named != c.named {
			t.Errorf("%d: %q %q", i, argv, named)
		}
	}
}

type opened struct {
	argv []string
	path string
	err  error
}

func openerFor(srv *Server, env map[string]string, o *opened) {
	srv.getenv = envOf(env)
	srv.goos = "linux"
	srv.startEditor = func(argv []string, path string) error {
		o.argv, o.path = argv, path
		return o.err
	}
}

func TestOpeningAShippedSchemaMakesTheCopyAndOpensIt(t *testing.T) {
	_, dir, srv := withSchemas(t)
	var o opened
	openerFor(srv, map[string]string{"MXKLAB_EDITOR": "myedit --new"}, &o)
	w := postOpen(srv.Routes(), "/api/annotation-schemas/timit/open", `{}`)
	file := filepath.Join(dir, "timit.yaml")
	if w.Code != 200 || o.path != file || !reflect.DeepEqual(o.argv, []string{"myedit", "--new"}) {
		t.Fatalf("%d %s %v", w.Code, w.Body.String(), o)
	}
	b, err := os.ReadFile(file)
	if err != nil || !strings.Contains(string(b), "#") {
		t.Fatalf("the copy is the shipped file with its comments: %v", err)
	}
	if listSchemas(t, srv.Routes())["timit"]["source"] != "user" {
		t.Fatal("the copy is the schema now")
	}
	// opened again, it is the person's file and is not copied again
	o = opened{}
	w = postOpen(srv.Routes(), "/api/annotation-schemas/timit/open", `{}`)
	if w.Code != 200 || o.path != file || !strings.Contains(w.Body.String(), `"copied":false`) {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}

func TestAnEditorThatFailsToStartIsSaidWithTheFileAndWhatToDo(t *testing.T) {
	_, _, srv := withSchemas(t)
	o := opened{err: errors.New("exit status 1")}
	openerFor(srv, map[string]string{"EDITOR": "micro"}, &o)
	w := postOpen(srv.Routes(), "/api/annotation-schemas/timit/open", `{}`)
	body := w.Body.String()
	if w.Code != 422 || !strings.Contains(body, "EDITOR (micro)") || !strings.Contains(body, "timit.yaml") || !strings.Contains(body, "MXKLAB_EDITOR") {
		t.Fatalf("%d %s", w.Code, body)
	}
}

func TestAShippedSchemaIsNotCopiedOverAFileOfTheSameName(t *testing.T) {
	_, dir, srv := withSchemas(t)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(dir, "timit.yaml")
	if err := os.WriteFile(other, []byte("not a schema: ["), 0o644); err != nil {
		t.Fatal(err)
	}
	var o opened
	openerFor(srv, nil, &o)
	w := postOpen(srv.Routes(), "/api/annotation-schemas/timit/open", `{}`)
	b, _ := os.ReadFile(other)
	if w.Code != 409 || o.path != "" || string(b) != "not a schema: [" {
		t.Fatalf("%d %s %q", w.Code, w.Body.String(), b)
	}
}

func TestNoSchemaIsNoSuchSchemaAndTheCloudOpensNothing(t *testing.T) {
	_, _, srv := withSchemas(t)
	var o opened
	openerFor(srv, nil, &o)
	if w := postOpen(srv.Routes(), "/api/annotation-schemas/nope/open", `{}`); w.Code != 404 || o.path != "" {
		t.Fatalf("%d", w.Code)
	}
	_, _, hosted := withSchemas(t)
	hosted.identity = func(h http.Handler) http.Handler { return h }
	openerFor(hosted, nil, &o)
	if w := postOpen(hosted.Routes(), "/api/annotation-schemas/timit/open", `{}`); w.Code != 403 || o.path != "" {
		t.Fatalf("%d", w.Code)
	}
}

func TestAProgramThatEndsAtOnceWithAnErrorIsReportedAndOneThatKeepsRunningIsNot(t *testing.T) {
	dir := t.TempDir()
	if err := startEditor([]string{"false"}, dir); err == nil {
		t.Error("a program that fails at once is an error")
	}
	if err := startEditor([]string{"true"}, dir); err != nil {
		t.Error(err)
	}
	if err := startEditor([]string{"sleep"}, "5"); err != nil {
		t.Errorf("one still running is the person's: %v", err)
	}
	if err := startEditor([]string{"no-such-program-xkl"}, dir); err == nil {
		t.Error("a program that is not there is an error")
	}
}

func TestAnOpenThatIsNotJSONStartsNothing(t *testing.T) {
	_, _, srv := withSchemas(t)
	var o opened
	openerFor(srv, nil, &o)
	for _, ct := range []string{"text/plain", "application/x-www-form-urlencoded", ""} {
		req := httptest.NewRequest("POST", "/api/annotation-schemas/timit/open", strings.NewReader("{}"))
		if ct != "" {
			req.Header.Set("Content-Type", ct)
		}
		w := httptest.NewRecorder()
		srv.Routes().ServeHTTP(w, req)
		if w.Code != 415 || o.path != "" {
			t.Errorf("%q: %d", ct, w.Code)
		}
	}
}

func postOpen(h http.Handler, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", path, strings.NewReader(body))
	r.Host = "127.0.0.1:8080"
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}
