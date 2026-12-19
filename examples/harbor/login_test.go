package main

import (
	"strings"
	"testing"

	"github.com/asphaltbuffet/sealeye/sealeyetest"
)

func TestLogin(t *testing.T) {
	t.Parallel()

	const token = "s3cret-fish"

	for name, opt := range map[string]sealeyetest.Option{
		"typed":                sealeyetest.Answer("Access token", token),
		"from the environment": sealeyetest.Env("HARBOR_TOKEN", token),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := sealeyetest.Run(t, newHarbor(), "login", opt)
			if got.Code != 0 || got.Stdout != "" || got.Stderr != "got a token of 11 characters, and threw it away\n" {
				t.Errorf("got %+v", got)
			}

			if strings.Contains(got.Stderr, token) {
				t.Error("the token was printed")
			}
		})
	}
}

func TestLoginNeedsAToken(t *testing.T) {
	t.Parallel()

	got := sealeyetest.Run(t, newHarbor(), "login", sealeyetest.Answer("Access token", ""))
	if got.Code != 2 || !strings.Contains(got.Stderr, "the token is empty") {
		t.Errorf("empty token: got %+v", got)
	}

	if got = sealeyetest.Run(t, newHarbor(), "login"); got.Code == 0 || !strings.Contains(got.Stderr, "HARBOR_TOKEN") {
		t.Errorf("in a pipe: got %+v", got)
	}
}
