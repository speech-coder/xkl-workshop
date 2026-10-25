package store

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// Limits that make a key usable everywhere it will live. S3 allows 1024 bytes
// in a key; common filesystems allow 255 in one name.
const (
	maxKeyBytes     = 1024
	maxSegmentBytes = 255
)

// reservedNames are device names Windows refuses as a file name, with or
// without an extension ("NUL.txt"). A key valid in the cloud but not on a
// Windows desktop would break sync, so they are refused everywhere.
var reservedNames = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true,
	"COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true,
	"LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

// tempPrefix marks the temporary file a Put writes beside its target before
// renaming it into place. No key may use it, so a temporary file can never be
// mistaken for an object, and a listing can skip them without asking.
const tempPrefix = ".tmp-"

// ValidKey reports whether key is a legal key, and says why not.
//
// This is a syntactic check and the first of two: a key that passes it can
// still resolve outside the store through a symlink, which only the
// implementation can see, and which Local checks on the RESOLVED path. Checking
// the input alone catches the obvious attempt and misses the rest.
//
// A key is slash-separated segments, none empty, none "." or "..", none
// starting with the temporary-file prefix, with no backslash (a separator on
// some systems, so "a\..\b" must not mean something other than it says), no
// control character, and valid UTF-8.
//
// It must also be a legal file name on every system the tree is synced to
// (the desktop and cloud trees are one tree, W39): at most 1024 bytes, no
// segment over 255, none of the characters <>:"|?* that Windows refuses, none
// ending in a dot or a space, and none that is a Windows device name.
func ValidKey(key string) error {
	if key == "" {
		return fmt.Errorf("%w: empty", ErrInvalidKey)
	}
	if !utf8.ValidString(key) {
		return fmt.Errorf("%w: not valid UTF-8", ErrInvalidKey)
	}
	if len(key) > maxKeyBytes {
		return fmt.Errorf("%w: longer than %d bytes", ErrInvalidKey, maxKeyBytes)
	}
	if strings.HasPrefix(key, "/") {
		return fmt.Errorf("%w: %q is absolute", ErrInvalidKey, key)
	}
	for _, r := range key {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("%w: %q has a control character", ErrInvalidKey, key)
		}
		if r == '\\' {
			return fmt.Errorf("%w: %q has a backslash", ErrInvalidKey, key)
		}
		if strings.ContainsRune(`<>:"|?*`, r) {
			return fmt.Errorf("%w: %q has %q, which Windows refuses in a file name", ErrInvalidKey, key, r)
		}
	}
	for seg := range strings.SplitSeq(key, "/") {
		switch {
		case seg == "":
			return fmt.Errorf("%w: %q has an empty segment", ErrInvalidKey, key)
		case seg == "." || seg == "..":
			return fmt.Errorf("%w: %q has a %q segment", ErrInvalidKey, key, seg)
		case strings.HasPrefix(seg, tempPrefix):
			return fmt.Errorf("%w: %q uses the reserved prefix %q", ErrInvalidKey, key, tempPrefix)
		case len(seg) > maxSegmentBytes:
			return fmt.Errorf("%w: a segment of %q is longer than %d bytes", ErrInvalidKey, key, maxSegmentBytes)
		case strings.HasSuffix(seg, ".") || strings.HasSuffix(seg, " "):
			return fmt.Errorf("%w: a segment of %q ends in a dot or a space", ErrInvalidKey, key)
		case reservedNames[strings.ToUpper(strings.SplitN(seg, ".", 2)[0])]:
			return fmt.Errorf("%w: a segment of %q is a Windows device name", ErrInvalidKey, key)
		}
	}
	return nil
}

// validPrefix is ValidKey for a listing prefix, where empty means everything.
func validPrefix(prefix string) error {
	if prefix == "" {
		return nil
	}
	return ValidKey(prefix)
}
