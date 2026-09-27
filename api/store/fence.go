package store

import (
	"context"
	"fmt"
	"io"
	"strings"
)

// Fence confines a Store to the keys below one prefix.
//
// In the cloud the bucket is shared (design 02): users' trees live under users/,
// and keys outside it belong to the operator (Q52), such as the existing corpus
// under lamit/. The gateway and the catalog have no business with those. Without
// a fence, the catalog's start-up scan would list the whole bucket and read every
// recording the operator put there to hash it; and a bug in the gateway's routing
// would reach an object that is not a user's. Behind a fence neither can even name
// one: a key outside the prefix is ErrInvalidKey, the same answer as for a key
// that is not a key (a caller cannot usefully tell them apart, and must not be
// able to find out what is there).
//
// Keys pass through unchanged. A fence on "users" is a view of the same store
// with only what is below "users/" in it; it is not a second namespace.
func Fence(inner Store, prefix string) (Store, error) {
	prefix = strings.TrimSuffix(prefix, "/")
	if err := ValidKey(prefix + "/x"); err != nil || prefix == "" {
		return nil, fmt.Errorf("fence prefix %q is not a folder of the store", prefix)
	}
	return &fenced{inner: inner, prefix: prefix}, nil
}

type fenced struct {
	inner  Store
	prefix string // without a trailing slash
}

var _ Store = (*fenced)(nil)

// check says whether key is a valid key below the fence.
func (f *fenced) check(key string) error {
	if err := ValidKey(key); err != nil {
		return err
	}
	if !strings.HasPrefix(key, f.prefix+"/") {
		return fmt.Errorf("%w: %q is outside this store", ErrInvalidKey, key)
	}
	return nil
}

func (f *fenced) Get(ctx context.Context, key string) (io.ReadCloser, Info, error) {
	if err := f.check(key); err != nil {
		return nil, Info{}, err
	}
	return f.inner.Get(ctx, key)
}

func (f *fenced) GetRange(ctx context.Context, key string, offset, length int64) (io.ReadCloser, Info, error) {
	if err := f.check(key); err != nil {
		return nil, Info{}, err
	}
	return f.inner.GetRange(ctx, key, offset, length)
}

func (f *fenced) Stat(ctx context.Context, key string) (Info, error) {
	if err := f.check(key); err != nil {
		return Info{}, err
	}
	return f.inner.Stat(ctx, key)
}

func (f *fenced) Put(ctx context.Context, key string, r io.Reader) (Info, error) {
	if err := f.check(key); err != nil {
		return Info{}, err
	}
	return f.inner.Put(ctx, key, r)
}

func (f *fenced) Delete(ctx context.Context, key string) error {
	if err := f.check(key); err != nil {
		return err
	}
	return f.inner.Delete(ctx, key)
}

// belowLister is a store that can list what is strictly below a folder without
// being asked for a prefix that also matches its neighbours (S3, where a prefix
// is plain text).
type belowLister interface {
	ListBelow(ctx context.Context, dir string) ([]Info, error)
}

// all lists everything inside the fence, and only that: not an object that is
// named like the fence itself (a store lists "at or below", so it would be
// there), which is not a key the fence lets anyone read.
func (f *fenced) all(ctx context.Context) ([]Info, error) {
	if b, ok := f.inner.(belowLister); ok {
		return b.ListBelow(ctx, f.prefix)
	}
	l, err := f.inner.List(ctx, f.prefix)
	out := l[:0:0]
	for _, i := range l {
		if strings.HasPrefix(i.Key, f.prefix+"/") {
			out = append(out, i)
		}
	}
	return out, err
}

// List lists what is at or below prefix and inside the fence. The empty prefix,
// and a prefix that is a folder above the fence, give everything inside it.
func (f *fenced) List(ctx context.Context, prefix string) ([]Info, error) {
	if err := validPrefix(prefix); err != nil {
		return nil, err
	}
	switch {
	case prefix == "", strings.HasPrefix(f.prefix+"/", prefix+"/"):
		return f.all(ctx)
	case prefix == f.prefix:
		return f.all(ctx)
	case strings.HasPrefix(prefix, f.prefix+"/"):
		return f.inner.List(ctx, prefix)
	}
	return nil, fmt.Errorf("%w: %q is outside this store", ErrInvalidKey, prefix)
}
