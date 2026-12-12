package main

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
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
	h := saveHandler(func(name, _ string) (string, error) { asked = name; return filepath.Join(dir, "chosen.csv"), nil })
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
	rec := post(t, saveHandler(func(string, string) (string, error) { return "", nil }), "?name=a.csv", "data")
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
		post(t, saveHandler(func(n, _ string) (string, error) { asked = n; return "", nil }), "?name="+strings.ReplaceAll(name, "\\", "%5C"), "x")
		if strings.ContainsAny(asked, "/\\") || asked == "" {
			t.Errorf("%q gave the dialog %q: a path got through", name, asked)
		}
	}
}

func TestANameIsNeeded(t *testing.T) {
	for _, q := range []string{"", "?name=", "?name=..", "?name=/"} {
		if rec := post(t, saveHandler(func(string, string) (string, error) { t.Fatal("asked"); return "", nil }), q, "x"); rec.Code != http.StatusBadRequest {
			t.Errorf("%q: status %d, want 400", q, rec.Code)
		}
	}
}

func TestAFileTooLargeIsRefusedBeforeTheDialog(t *testing.T) {
	old := maxSave
	maxSave = 1000
	defer func() { maxSave = old }()
	big := strings.Repeat("x", 1001)
	rec := post(t, saveHandler(func(string, string) (string, error) { t.Fatal("the dialog was opened"); return "", nil }), "?name=a.csv", big)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("status %d, want 413", rec.Code)
	}
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) { clear(p); return len(p), nil }

// A take of an hour is hundreds of megabytes (design 20): it goes to a file as it arrives, and is not held in memory.
func TestALongTakeIsWrittenAsItArrivesAndIsAllThere(t *testing.T) {
	const size = 80 << 20
	dir := t.TempDir()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/__shell/save?name=t.wav", io.LimitReader(zeros{}, size))
	saveHandler(func(string, string) (string, error) { return filepath.Join(dir, "t.wav"), nil }).ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if fi, err := os.Stat(filepath.Join(dir, "t.wav")); err != nil || fi.Size() != size {
		t.Errorf("size %v, err %v, want %d", fi, err, size)
	}
}

func TestNothingIsLeftInTheTempFolderAfterASaveOrACancel(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	post(t, saveHandler(func(string, string) (string, error) { return filepath.Join(t.TempDir(), "a.csv"), nil }), "?name=a.csv", "data")
	post(t, saveHandler(func(string, string) (string, error) { return "", nil }), "?name=a.csv", "data")
	post(t, saveHandler(func(string, string) (string, error) { return filepath.Join(t.TempDir(), "no", "dir.csv"), nil }), "?name=a.csv", "data")
	if left, _ := os.ReadDir(tmp); len(left) != 0 {
		t.Errorf("%d files left in the temp folder", len(left))
	}
}

func TestAFailureToWriteIsSaidNotHidden(t *testing.T) {
	rec := post(t, saveHandler(func(string, string) (string, error) { return filepath.Join(t.TempDir(), "no", "such", "dir.csv"), nil }), "?name=a.csv", "x")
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

type failAfter struct {
	n   int
	err error
}

func (f *failAfter) Read(p []byte) (int, error) {
	if f.n <= 0 {
		return 0, f.err
	}
	k := min(len(p), f.n)
	clear(p[:k])
	f.n -= k
	return k, nil
}
func (f *failAfter) Seek(int64, int) (int64, error) { return 0, nil }

func TestACopyThatFailsHalfWayLeavesTheFileThatWasThereAndNoLeftovers(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "take.wav")
	if err := os.WriteFile(path, []byte("the old take"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := copyTo(&failAfter{n: 1000, err: io.ErrUnexpectedEOF}, path); err == nil {
		t.Fatal("no error from a copy that failed")
	}
	if got, _ := os.ReadFile(path); string(got) != "the old take" {
		t.Errorf("the file was %q after a failed copy: the old take must stay", got)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("%d entries in the folder, want only the old file", len(entries))
	}
}

func TestACopyThatSucceedsReplacesTheFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "take.wav")
	_ = os.WriteFile(path, []byte("old"), 0o644)
	if err := copyTo(strings.NewReader("new take"), path); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != "new take" {
		t.Errorf("file %q", got)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("%d entries, want 1", len(entries))
	}
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, errors.New("no space left on device") }

func TestAFailureToStoreTheUploadIsOursAndAFailureToReadItIsThePages(t *testing.T) {
	readErr, writeErr := receive(brokenWriter{}, strings.NewReader("some bytes"))
	if writeErr == nil || readErr != nil {
		t.Errorf("a full disk: read %v, write %v", readErr, writeErr)
	}
	readErr, writeErr = receive(io.Discard, &failAfter{n: 10, err: io.ErrUnexpectedEOF})
	if readErr == nil || writeErr != nil {
		t.Errorf("a body that broke off: read %v, write %v", readErr, writeErr)
	}
}

func TestTheDialogStartsInTheFolderThePageNamesWhenItIsOneAndNowhereElseWhenItIsNot(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "f.txt")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ dir, want string }{{dir, dir}, {filepath.Join(dir, "gone"), ""}, {file, ""}, {"", ""}} {
		var got = "unset"
		post(t, saveHandler(func(_, d string) (string, error) { got = d; return "", nil }), "?name=a.wav&dir="+url.QueryEscape(c.dir), "x")
		if got != c.want {
			t.Errorf("dir %q: the dialog was given %q, want %q", c.dir, got, c.want)
		}
	}
}

func TestTheShellMarksItsAnswersSoThePageCanTellItsFailuresFromNoShell(t *testing.T) {
	rec := post(t, saveHandler(func(string, string) (string, error) { return "", errors.New("boom") }), "?name=a.wav", "x")
	if rec.Code != 500 || rec.Header().Get("X-XKL-Shell") == "" {
		t.Errorf("status %d, header %q", rec.Code, rec.Header().Get("X-XKL-Shell"))
	}
}
