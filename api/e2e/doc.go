// Package e2e holds the end-to-end tests: they compile the real binary, start it
// as a command-line process with a configuration file and environment variables,
// and talk to it over HTTP, then look at what it left in the store.
//
// Cloud mode runs against an in-memory S3 server by default (internal/s3fake) and
// against a real one when XKL_S3_TEST_ENDPOINT, XKL_S3_TEST_ACCESS_KEY,
// XKL_S3_TEST_SECRET_KEY and XKL_S3_TEST_BUCKET are set. Set XKL_BIN to use a
// binary already built instead of building one.
package e2e
