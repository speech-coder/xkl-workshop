package server

import (
	"errors"
	"fmt"
	"mime"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/speech-coder/xkl-workshop/api/annotation"
)

// A schema's file is opened in the person's editor from here (design 13 §5.3). Desktop only: the cloud has no local file, and a
// web page that starts programs is not built. The program is named by MXKLAB_EDITOR, else VISUAL, else EDITOR, else the system's
// own way of opening a file; it is started with the file's path as its one argument and no shell, and what is started never
// comes from a request. A shipped schema is copied to the user's folder first (it is the copy that is edited, as with any edit).

// editorCommand is the program that opens a file and the arguments before the path, from the environment; none set gives the
// system's. It is split on spaces and not run through a shell, so a quoted path with a space in it is not understood: a script
// that does is the thing to name.
func editorCommand(getenv func(string) string, goos string) (argv []string, named string) {
	for _, k := range []string{"MXKLAB_EDITOR", "VISUAL", "EDITOR"} {
		if v := strings.Fields(getenv(k)); len(v) > 0 {
			return v, k
		}
	}
	switch goos {
	case "darwin":
		return []string{"open"}, ""
	case "windows":
		return []string{"rundll32", "url.dll,FileProtocolHandler"}, ""
	}
	return []string{"xdg-open"}, ""
}

// startEditor starts the editor on the file and returns once it is known to have started. A program that ends within a moment
// with an error is reported (a terminal editor named by EDITOR, started without a terminal, does that); one that is still running,
// or ended well, is the person's now.
func startEditor(argv []string, path string) error {
	if len(argv) == 0 {
		return errors.New("no editor")
	}
	cmd := exec.Command(argv[0], append(append([]string{}, argv[1:]...), path)...)
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return err
	case <-time.After(600 * time.Millisecond):
		return nil
	}
}

func (s *Server) openSchema(w http.ResponseWriter, r *http.Request) {
	if s.identity != nil {
		writeError(w, http.StatusForbidden, "schemas are not opened here", "schema files are opened by the desktop application")
		return
	}
	if s.schemasDir == "" {
		writeError(w, http.StatusInternalServerError, "there is no folder for your schemas", "the application was started without one")
		return
	}
	// a page of another site can send a form or a text/plain body without being asked first; the desktop guard refuses it too, and
	// this does not depend on the guard being there
	if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "send application/json", "this starts a program, so it is not taken from a form")
		return
	}
	// the copy is made under the lock that edits take, and the editor is started after it: starting may wait for the program
	target, copied, ok := func() (string, bool, bool) {
		s.schemaEdit.Lock()
		defer s.schemaEdit.Unlock()
		list, _ := s.availableSchemas()
		var cur *annotation.Available
		for i := range list {
			if id := r.PathValue("id"); list[i].Schema.ShortName == id || *list[i].Schema.ID == id {
				cur = &list[i]
				break
			}
		}
		if cur == nil {
			writeError(w, http.StatusNotFound, "no such schema", "name one of GET /api/annotation-schemas by its short_name or id")
			return "", false, false
		}
		if cur.Source != "shipped" {
			return cur.Path, false, true
		}
		target := filepath.Join(s.schemasDir, cur.File)
		if _, err := os.Stat(target); err == nil {
			writeError(w, http.StatusConflict, "a file of that name is in your schemas folder", target+" cannot be used as this schema (it has another id, or it is not a valid schema file): move it, or fix it")
			return "", false, false
		}
		if err := writeFileAtomic(target, cur.Text); err != nil {
			writeError(w, http.StatusInternalServerError, "your copy of the schema was not made", err.Error())
			return "", false, false
		}
		return target, true, true
	}()
	if !ok {
		return
	}
	getenv, goos, start := s.getenv, s.goos, s.startEditor
	if getenv == nil {
		getenv = os.Getenv
	}
	if goos == "" {
		goos = runtime.GOOS
	}
	if start == nil {
		start = startEditor
	}
	argv, named := editorCommand(getenv, goos)
	if err := start(argv, target); err != nil {
		how := "the system's way of opening a file (" + argv[0] + ")"
		if named != "" {
			how = named + " (" + strings.Join(argv, " ") + ")"
		}
		hint := "name a graphical editor in the environment variable MXKLAB_EDITOR (a terminal editor, named by VISUAL or EDITOR, cannot be started from here)"
		writeError(w, http.StatusUnprocessableEntity, "the schema file was not opened", fmt.Sprintf("%s did not start: %v. The file is %s. %s", how, err, target, hint))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": target, "copied": copied, "editor": strings.Join(argv, " ")})
}
