package main

import (
	"strings"
	"testing"
)

// With no per-user folder known (no HOME, XDG_DATA_HOME or XDG_CONFIG_HOME) the files must not
// go wherever the program happens to have been started: it stops and says how to choose one.
func TestNoDataFolderIsAnErrorThatSaysWhatToDo(t *testing.T) {
	err := requireData("")
	if err == nil {
		t.Fatal("an empty data folder was accepted: files would go under the launch directory")
	}
	if !strings.Contains(err.Error(), "-data") {
		t.Errorf("the error does not say how to choose a folder: %v", err)
	}
	if err := requireData("/home/u/.local/share/mxklab"); err != nil {
		t.Errorf("a folder was refused: %v", err)
	}
}
