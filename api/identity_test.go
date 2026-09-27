package main

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/speech-coder/xkl-workshop/api/config"
)

func TestTheDesktopsFixedUserHasNoProtection(t *testing.T) {
	c := config.Default()
	c.Objects.Root = t.TempDir()
	c.Objects.DevUser = "me"
	idn, err := openIdentity(context.Background(), c, quiet())
	if err != nil || idn.protect != nil {
		t.Fatalf("%v %v", err, idn.protect != nil)
	}
	id, err := idn.auth.Authenticate(httptest.NewRequest("GET", "/", nil))
	if err != nil || id.UserID != "me" {
		t.Errorf("%+v %v", id, err)
	}
}
