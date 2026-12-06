package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func post(t *testing.T, h http.Handler, query, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/__shell/save"+query, strings.NewReader(body)))
	return rec
}

func TestASavedFileIsWrittenWhereTheDialogSaysAndTheAnswerSaysWhere(t *testing.T) {
	dir := t.TempDir()
	var asked string
	h := saveHandler(func(name string) (string, error) { asked = name; return filepath.Join(dir, "chosen.csv"), nil })
	rec := post(t, h, "?name=a.csv", "x,y\r\n1,2\r\n")
	if rec.Code != 200 || !strings.Contains(rec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("status %d, type %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	if asked != "a.csv" {
		t.Errorf("the dialog was given %q, want the page's name as the suggestion", asked)
	}
	got, err := os.ReadFile(filepath.Join(dir, "chosen.csv"))
	if err != nil || string(got) != "x,y\r\n1,2\r\n" {
		t.Errorf("file %q, err %v: the bytes must arrive as they were sent", got, err)
	}
	if !strings.Contains(rec.Body.String(), filepath.Join(dir, "chosen.csv")) {
		t.Errorf("the answer %q does not say where", rec.Body.String())
	}
}

func TestCancellingTheDialogWritesNothingAndSaysSo(t *testing.T) {
	dir := t.TempDir()
	rec := post(t, saveHandler(func(string) (string, error) { return "", nil }), "?name=a.csv", "data")
	if rec.Code != http.StatusNoContent {
		t.Errorf("status %d, want 204", rec.Code)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("%d files written after a cancel", len(entries))
	}
}

func TestTheNameIsOnlyASuggestionAndCannotNameAPlace(t *testing.T) {
	for _, name := range []string{"../../etc/x.csv", "..\\..\\x.csv", "/etc/passwd", "a/b/c.csv"} {
		var asked string
		post(t, saveHandler(func(n string) (string, error) { asked = n; return "", nil }), "?name="+strings.ReplaceAll(name, "\\", "%5C"), "x")
		if strings.ContainsAny(asked, "/\\") || asked == "" {
			t.Errorf("%q gave the dialog %q: a path got through", name, asked)
		}
	}
}

func TestANameIsNeeded(t *testing.T) {
	for _, q := range []string{"", "?name=", "?name=..", "?name=/"} {
		if rec := post(t, saveHandler(func(string) (string, error) { t.Fatal("asked"); return "", nil }), q, "x"); rec.Code != http.StatusBadRequest {
			t.Errorf("%q: status %d, want 400", q, rec.Code)
		}
	}
}

func TestAFileTooLargeIsRefusedBeforeTheDialog(t *testing.T) {
	big := strings.Repeat("x", maxSave+1)
	rec := post(t, saveHandler(func(string) (string, error) { t.Fatal("the dialog was opened"); return "", nil }), "?name=a.csv", big)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("status %d, want 413", rec.Code)
	}
}

func TestAFailureToWriteIsSaidNotHidden(t *testing.T) {
	rec := post(t, saveHandler(func(string) (string, error) { return filepath.Join(t.TempDir(), "no", "such", "dir.csv"), nil }), "?name=a.csv", "x")
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status %d, want 500", rec.Code)
	}
}

func TestAFolderIsAnsweredWhereTheDialogSays(t *testing.T) {
	dir := t.TempDir()
	rec := httptest.NewRecorder()
	folderHandler(func() (string, error) { return dir, nil }).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/__shell/folder", nil))
	if rec.Code != 200 || !strings.Contains(rec.Header().Get("Content-Type"), "application/json") || !strings.Contains(rec.Body.String(), dir) {
		t.Errorf("status %d, type %q, body %q", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
}

func TestCancellingTheFolderDialogSaysSo(t *testing.T) {
	rec := httptest.NewRecorder()
	folderHandler(func() (string, error) { return "", nil }).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/__shell/folder", nil))
	if rec.Code != http.StatusNoContent {
		t.Errorf("status %d, want 204", rec.Code)
	}
}

func TestAFolderDialogThatFailsIsAnError(t *testing.T) {
	rec := httptest.NewRecorder()
	folderHandler(func() (string, error) { return "", os.ErrPermission }).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/__shell/folder", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status %d, want 500", rec.Code)
	}
}
