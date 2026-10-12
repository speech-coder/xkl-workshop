// Package annotation holds the rules an editor follows when it changes an annotation: which lanes nest
// in which, what counts as the same instant in two lanes, and which lanes never move. They are the
// "annotation schema" of docs/annotation-schema-defaults.md, kept in YAML files a person can read, edit
// and ship with a corpus (W55).
//
// A file is a Schema: a struct whose yaml attributes ARE the format, and whose scalar fields are pointers
// so that a file says only what it changes. Layers are merged over the built-in defaults into Rules, the
// concrete values the editor uses. Nothing here reads a recording or edits one.
package annotation
