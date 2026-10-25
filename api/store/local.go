package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"syscall"
)

// maxFolderRetries bounds how often Put re-makes a folder that something
// OUTSIDE this process removed between making it and using it. Inside the
// process the folders lock makes that impossible; this is for a person tidying
// the folder by hand while the app runs.
const maxFolderRetries = 5

// Private by default: this holds a person's recordings and annotations, so
// other accounts on the machine get no access unless the user gives it. The
// desktop profile keeps it in the home directory (W39).
const (
	dirMode  = 0o700
	fileMode = 0o600
)

// Local is a Store on a folder.
type Local struct {
	// root is absolute and has its symlinks resolved, so that "inside the
	// root" is a comparison of like with like.
	root string

	// folders keeps Put and the pruning of empty folders from overlapping.
	// Put makes a folder and then creates its temporary file in it; in between
	// the folder is empty, and a Delete pruning empty folders would remove it
	// from under the Put. Retrying cannot cure that, since each retry can be
	// pruned again, so they are excluded instead: Put holds the read side
	// across those two steps, pruning takes the write side. Once the temporary
	// file exists the folder is not empty and pruning leaves it alone.
	//
	// This covers one process, which is the deployment: a store has a single
	// orchestrator (design 02). Anything else removing folders in the store is
	// outside it, and is what the small retry in Put is for.
	folders sync.RWMutex
}

var _ Store = (*Local)(nil)

// OpenLocal opens the store at root, creating the folder if it is not there:
// the first run of the desktop app starts with no ~/.mxklab.
func OpenLocal(root string) (*Local, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve store root: %w", err)
	}
	if err := os.MkdirAll(abs, dirMode); err != nil {
		return nil, fmt.Errorf("create store root %s: %w", abs, err)
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, fmt.Errorf("resolve store root %s: %w", abs, err)
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return nil, fmt.Errorf("store root %s: %w", resolved, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("store root %s is not a directory", resolved)
	}
	return &Local{root: resolved}, nil
}

// Root is where the store lives, for the startup log. Callers outside this
// package address objects by key, never by path.
func (l *Local) Root() string { return l.root }

// inside reports whether p is the root or below it. p must already be
// resolved: comparing an unresolved path against the root is the check that
// passes for a symlink pointing out.
func (l *Local) inside(p string) bool {
	rel, err := filepath.Rel(l.root, p)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// cause strips the file path an operating system error carries and keeps what
// went wrong. os.PathError and os.LinkError print the path on disk, and where
// a store lives is private to it; errors.Is still sees the cause, so
// ErrPermission, ErrNotExist and the rest keep working.
func cause(err error) error {
	if pe, ok := errors.AsType[*fs.PathError](err); ok {
		return pe.Err
	}
	if le, ok := errors.AsType[*os.LinkError](err); ok {
		return le.Err
	}
	if se, ok := errors.AsType[*os.SyscallError](err); ok {
		return se.Err
	}
	return err
}

// opErr describes a failed operation by key.
func opErr(op, key string, err error) error {
	return fmt.Errorf("%s %q: %w", op, key, cause(err))
}

func notExist(err error) bool {
	// ENOTDIR: a component of the path is an object, as in "a/b" when "a" is a
	// file. There is nothing at "a/b" either way.
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}

// parentDir resolves where the directory holding key is, confining it to the
// root, and returns it with the object's name.
//
// The check is on the RESOLVED path. The deepest ancestor that exists is
// resolved through symlinks and compared against the root; the part below it,
// which does not exist yet, cannot contain a link. Validating the key alone
// would catch "../x" and miss a symlink already in the store that points out.
func (l *Local) parentDir(key string) (dir, name string, err error) {
	if err := ValidKey(key); err != nil {
		return "", "", err
	}
	full := filepath.Join(l.root, filepath.FromSlash(key))

	// The folder found by the Lstat can be pruned by a concurrent Delete
	// before EvalSymlinks looks at it. That is a folder that no longer exists,
	// not one that leads outside the store, so it is resolved again; only an
	// ancestor that exists and resolves elsewhere is an escape.
	for range 5 {
		existing := filepath.Dir(full)
		var missing []string
		for {
			if _, statErr := os.Lstat(existing); statErr == nil {
				break
			} else if !notExist(statErr) {
				return "", "", opErr("resolve", key, statErr)
			}
			next := filepath.Dir(existing)
			if next == existing {
				return "", "", fmt.Errorf("%w: %q", ErrInvalidKey, key)
			}
			missing = append([]string{filepath.Base(existing)}, missing...)
			existing = next
		}
		resolved, evalErr := filepath.EvalSymlinks(existing)
		if evalErr != nil {
			if notExist(evalErr) {
				continue // pruned since it was seen; look again
			}
			return "", "", fmt.Errorf("%w: %q resolves outside the store", ErrInvalidKey, key)
		}
		if !l.inside(resolved) {
			return "", "", fmt.Errorf("%w: %q resolves outside the store", ErrInvalidKey, key)
		}
		return filepath.Join(append([]string{resolved}, missing...)...), filepath.Base(full), nil
	}
	return "", "", fmt.Errorf("resolve %q: the store kept changing underneath it", key)
}

// object finds the regular file for key. A symlink is followed only if it
// ends inside the store; anything else is not an object.
func (l *Local) object(key string) (string, fs.FileInfo, error) {
	dir, name, err := l.parentDir(key)
	if err != nil {
		return "", nil, err
	}
	p := filepath.Join(dir, name)
	fi, err := os.Lstat(p)
	if err != nil {
		if notExist(err) {
			return "", nil, fmt.Errorf("%w: %q", ErrNotFound, key)
		}
		return "", nil, opErr("stat", key, err)
	}
	if fi.Mode()&fs.ModeSymlink != 0 {
		target, err := filepath.EvalSymlinks(p)
		if err != nil {
			return "", nil, fmt.Errorf("%w: %q", ErrNotFound, key) // dangling
		}
		if !l.inside(target) {
			return "", nil, fmt.Errorf("%w: %q resolves outside the store", ErrInvalidKey, key)
		}
		p = target
		if fi, err = os.Stat(p); err != nil {
			return "", nil, opErr("stat", key, err)
		}
	}
	if !fi.Mode().IsRegular() {
		return "", nil, fmt.Errorf("%w: %q", ErrNotFound, key) // a prefix, not an object
	}
	return p, fi, nil
}

func (l *Local) info(key string, fi fs.FileInfo) Info {
	return Info{Key: key, Size: fi.Size(), ModTime: fi.ModTime()}
}

func (l *Local) Stat(ctx context.Context, key string) (Info, error) {
	if err := ctx.Err(); err != nil {
		return Info{}, err
	}
	_, fi, err := l.object(key)
	if err != nil {
		return Info{}, err
	}
	return l.info(key, fi), nil
}

func (l *Local) Get(ctx context.Context, key string) (io.ReadCloser, Info, error) {
	if err := ctx.Err(); err != nil {
		return nil, Info{}, err
	}
	p, fi, err := l.object(key)
	if err != nil {
		return nil, Info{}, err
	}
	f, err := os.Open(p)
	if err != nil {
		if notExist(err) {
			return nil, Info{}, fmt.Errorf("%w: %q", ErrNotFound, key)
		}
		return nil, Info{}, opErr("open", key, err)
	}
	// Describe what was opened. The Info from the lookup above belongs to
	// whatever was at the name a moment ago, which a concurrent Put may have
	// replaced since.
	if opened, statErr := f.Stat(); statErr == nil && opened.Mode().IsRegular() {
		fi = opened
	}
	return f, l.info(key, fi), nil
}

// GetRange opens part of an object.
func (l *Local) GetRange(ctx context.Context, key string, offset, length int64) (io.ReadCloser, Info, error) {
	if offset < 0 {
		return nil, Info{}, fmt.Errorf("%w: offset %d", ErrInvalidRange, offset)
	}
	rc, info, err := l.Get(ctx, key)
	if err != nil {
		return nil, Info{}, err
	}
	f := rc.(*os.File)
	if offset > info.Size {
		_ = f.Close()
		return nil, Info{}, fmt.Errorf("%w: offset %d is past the end of %q (%d bytes)", ErrInvalidRange, offset, key, info.Size)
	}
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		_ = f.Close()
		return nil, Info{}, opErr("seek in", key, err)
	}
	if length < 0 {
		return f, info, nil
	}
	return limitedFile{io.LimitReader(f, length), f}, info, nil
}

// limitedFile reads part of a file and closes all of it.
type limitedFile struct {
	io.Reader
	f *os.File
}

func (l limitedFile) Close() error { return l.f.Close() }

// ctxReader stops a copy when the context ends, between reads. Without it a
// cancelled upload would run to the end of a slow connection.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

func (l *Local) Put(ctx context.Context, key string, r io.Reader) (Info, error) {
	if err := ctx.Err(); err != nil {
		return Info{}, err
	}
	dir, name, err := l.parentDir(key)
	if err != nil {
		return Info{}, err
	}
	target := filepath.Join(dir, name)
	if fi, statErr := os.Lstat(target); statErr == nil && fi.IsDir() {
		// A folder is in the way. Folders left empty by a crash or a race are
		// debris, not objects, and are cleared; one that holds an object is a
		// real conflict.
		l.folders.Lock()
		cleared := removeEmptyTree(target)
		l.folders.Unlock()
		if !cleared {
			return Info{}, fmt.Errorf("%w: %q is a prefix of stored objects", ErrConflict, key)
		}
	}
	top := deepestExisting(dir) // what already exists, to sync what is new

	// The temporary file sits in the target's own directory so the rename
	// stays on one filesystem, where it is atomic. A concurrent Delete may
	// remove an empty folder between the MkdirAll and the CreateTemp, so a
	// vanished folder is made again rather than reported.
	var tmp *os.File
	for attempt := 0; ; attempt++ {
		l.folders.RLock()
		err := os.MkdirAll(dir, dirMode)
		if err == nil {
			tmp, err = os.CreateTemp(dir, tempPrefix+"*")
		}
		l.folders.RUnlock()
		if err == nil {
			break
		}
		if errors.Is(err, syscall.ENOTDIR) {
			return Info{}, fmt.Errorf("%w: part of %q is a stored object", ErrConflict, key)
		}
		// ENOENT means a folder was pruned under us, between making it and
		// using it (MkdirAll makes parents first). EEXIST is the same race seen
		// from the other side: MkdirAll found the folder there, and by the
		// time it looked again a Delete had removed it. Make it again.
		if (notExist(err) || errors.Is(err, fs.ErrExist)) && attempt < maxFolderRetries {
			continue
		}
		return Info{}, opErr("create folder for", key, err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tmp.Close()
			_ = os.Remove(tmp.Name())
		}
	}()
	if err := tmp.Chmod(fileMode); err != nil {
		return Info{}, opErr("write", key, err)
	}

	sum := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, sum), ctxReader{ctx, r})
	if err != nil {
		return Info{}, opErr("write", key, err)
	}
	if err := tmp.Sync(); err != nil {
		return Info{}, opErr("write", key, err)
	}
	// Describe the file BEFORE it is renamed into place. After the rename the
	// name belongs to whoever writes or deletes next, and looking it up again
	// would report their object, or fail for a write that had already landed.
	fi, err := tmp.Stat()
	if err != nil {
		return Info{}, opErr("write", key, err)
	}
	if err := tmp.Close(); err != nil {
		return Info{}, opErr("write", key, err)
	}
	if err := os.Rename(tmp.Name(), target); err != nil {
		return Info{}, opErr("write", key, err)
	}
	committed = true
	syncUp(dir, top)

	out := l.info(key, fi)
	out.Size = n
	out.SHA256 = hex.EncodeToString(sum.Sum(nil))
	return out, nil
}

// deepestExisting is the nearest ancestor of dir, or dir itself, that exists.
func deepestExisting(dir string) string {
	for p := dir; ; p = filepath.Dir(p) {
		if _, err := os.Lstat(p); err == nil || filepath.Dir(p) == p {
			return p
		}
	}
}

// removeEmptyTree removes dir and everything below it if that is nothing but
// empty folders, and reports whether it did. It never removes a file.
func removeEmptyTree(dir string) bool {
	var dirs []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return errNotEmpty
		}
		dirs = append(dirs, p)
		return nil
	})
	if err != nil {
		return false
	}
	for _, dir := range slices.Backward(dirs) { // children before parents
		if os.Remove(dir) != nil {
			return false
		}
	}
	return true
}

var errNotEmpty = errors.New("not empty")

// syncDir makes the rename itself durable. Best effort: some filesystems and
// platforms cannot sync a directory, and the object is already complete.
func syncDir(dir string) {
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
}

// syncUp makes a new object durable together with any folders created for it:
// the folder holding it, and each parent up to the first that already existed.
// Syncing only the last folder would let a crash drop a whole new subtree
// although Put had returned.
func syncUp(dir, top string) {
	for p := dir; ; p = filepath.Dir(p) {
		syncDir(p)
		if p == top || filepath.Dir(p) == p {
			return
		}
	}
}

func (l *Local) Delete(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	dir, name, err := l.parentDir(key)
	if err != nil {
		return err
	}
	p := filepath.Join(dir, name)
	fi, err := os.Lstat(p)
	if err != nil {
		if notExist(err) {
			return fmt.Errorf("%w: %q", ErrNotFound, key)
		}
		return opErr("delete", key, err)
	}
	if fi.IsDir() {
		return fmt.Errorf("%w: %q", ErrNotFound, key) // a prefix, not an object
	}
	if fi.Mode()&fs.ModeSymlink != 0 {
		// A link to a folder is a prefix under another name, which Get and
		// Stat already call "not an object"; Delete agrees. A link to a file,
		// inside the store or out, or one that leads nowhere, is just a name,
		// and removing a name is safe.
		if target, err := os.Stat(p); err == nil && target.IsDir() {
			return fmt.Errorf("%w: %q", ErrNotFound, key)
		}
	}
	// Removes the name. For a symlink that is the link, never what it points
	// at, so a link out of the store cannot be used to delete outside it.
	if err := os.Remove(p); err != nil {
		if notExist(err) {
			return fmt.Errorf("%w: %q", ErrNotFound, key)
		}
		return opErr("delete", key, err)
	}
	l.folders.Lock()
	l.pruneEmpty(dir)
	l.folders.Unlock()
	syncDir(dir)
	return nil
}

// pruneEmpty removes dir, and then each parent, while they are empty, stopping
// at the root. os.Remove refuses a folder that holds anything, so this cannot
// take an object with it, and a Put that has just put a file in the folder
// simply makes it non-empty.
func (l *Local) pruneEmpty(dir string) {
	for p := dir; p != l.root && l.inside(p); p = filepath.Dir(p) {
		if os.Remove(p) != nil {
			return
		}
	}
}

func (l *Local) List(ctx context.Context, prefix string) ([]Info, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := validPrefix(prefix); err != nil {
		return nil, err
	}
	start := l.root
	if prefix != "" {
		dir, name, err := l.parentDir(prefix)
		if err != nil {
			return nil, err
		}
		start = filepath.Join(dir, name)
	}
	fi, err := os.Lstat(start)
	if err != nil {
		if notExist(err) {
			return nil, nil
		}
		return nil, opErr("list", prefix, err)
	}
	// A listing does not follow symlinks. Keys come out under the name they
	// were asked for, and a link would have them come out under another.
	if fi.Mode().IsRegular() {
		if isTemp(fi.Name()) {
			return nil, nil
		}
		return []Info{l.info(prefix, fi)}, nil
	}
	if !fi.IsDir() {
		return nil, nil
	}

	var out []Info
	err = filepath.WalkDir(start, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			// Something vanished between being listed and being read, which
			// is what a store in use looks like. Carry on without it.
			if notExist(walkErr) {
				return nil
			}
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if d.IsDir() {
			if p != start && isTemp(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || isTemp(d.Name()) {
			return nil
		}
		rel, err := filepath.Rel(start, p)
		if err != nil {
			return err
		}
		key := filepath.ToSlash(rel)
		if prefix != "" {
			key = path.Join(prefix, key)
		}
		// A listing never returns a key the store would then refuse. A file
		// somebody dropped into the folder by hand with a name no key can
		// have is not an object.
		if ValidKey(key) != nil {
			return nil
		}
		entry, err := d.Info()
		if err != nil {
			if notExist(err) {
				return nil
			}
			return err
		}
		out = append(out, l.info(key, entry))
		return nil
	})
	if err != nil {
		return nil, opErr("list", prefix, err)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

func isTemp(name string) bool { return strings.HasPrefix(name, tempPrefix) }
