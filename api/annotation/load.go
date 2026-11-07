package annotation

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// FileName is the schema file looked for in a corpus folder and in the folders under it.
const FileName = "schema.yaml"

// Load finds the rules for a recording that lives in recordingDir, under corpusRoot. From the least to
// the most specific, the layers are: the built-in defaults, the user's own file (userFile, which may be
// empty or absent), then a schema.yaml in corpusRoot and in each folder down to recordingDir. The more
// specific layer wins, and a file says only what it changes.
//
// A file that exists and is wrong is an error naming it, never skipped: skipping would change what an edit
// does without saying so. A file that does not exist is not an error. The second result lists the files
// that were used, least specific first, for the person who asks where a rule came from.
func Load(corpusRoot, recordingDir, userFile string) (Rules, []string, error) {
	return LoadUnder(corpusRoot, recordingDir, userFile, nil)
}

// LoadUnder is Load with one more layer, between the built-in defaults and everything else: the annotation schema an
// annotation was made under (nil for none, as for one imported from a TextGrid). Its rules are the annotation's own; the
// user's file and the corpus's schema.yaml files, which are about more than one recording, are more specific and win.
func LoadUnder(corpusRoot, recordingDir, userFile string, under *Schema) (Rules, []string, error) {
	rules, err := Defaults()
	if err != nil {
		return Rules{}, nil, err
	}
	var used []string
	if under != nil {
		if rules, err = rules.With(under); err != nil {
			return Rules{}, nil, &Error{Source: "the annotation's schema " + under.Name, Err: err}
		}
	}
	layer := func(file string) error {
		data, err := os.ReadFile(file)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return &Error{Source: file, Err: err}
		}
		s, err := Parse(data, file)
		if err != nil {
			return err
		}
		if rules, err = rules.With(s); err != nil {
			return &Error{Source: file, Err: err}
		}
		used = append(used, file)
		return nil
	}
	if userFile != "" {
		if err := layer(userFile); err != nil {
			return Rules{}, nil, err
		}
	}
	dirs, err := foldersDown(corpusRoot, recordingDir)
	if err != nil {
		return Rules{}, nil, err
	}
	for _, d := range dirs {
		if err := layer(filepath.Join(d, FileName)); err != nil {
			return Rules{}, nil, err
		}
	}
	return rules, used, nil
}

// foldersDown lists root, then each folder on the way to dir, ending with dir. Both are resolved through
// symbolic links first, so a link inside the corpus that leads out of it does not put another folder's
// schema.yaml among the layers. The folders returned are the resolved ones.
func foldersDown(root, dir string) ([]string, error) {
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, fmt.Errorf("the corpus %s: %w", root, err)
	}
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, fmt.Errorf("the recording's folder %s: %w", dir, err)
	}
	rel, err := filepath.Rel(realRoot, realDir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return nil, fmt.Errorf("%s is not inside the corpus %s", dir, root)
	}
	out := []string{realRoot}
	if rel == "." {
		return out, nil
	}
	cur := realRoot
	for part := range strings.SplitSeq(rel, string(filepath.Separator)) {
		cur = filepath.Join(cur, part)
		out = append(out, cur)
	}
	return out, nil
}
