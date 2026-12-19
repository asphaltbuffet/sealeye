package main

import (
	"context"
	"unicode/utf8"

	"github.com/asphaltbuffet/sealeye"
)

func newLogin() *sealeye.Command[sealeye.None, sealeye.None] {
	return &sealeye.Command[sealeye.None, sealeye.None]{
		Name:  "login",
		Short: "ask for a token, then throw it away",
		Long: "Ask for a token, then throw it away.\n\n" +
			"The token comes from $HARBOR_TOKEN or a prompt. There is no flag for it,\n" +
			"because other users can see a program's flags.",
		Run: login,
	}
}

func login(ctx context.Context, io *sealeye.IO, _ sealeye.None) (sealeye.None, error) {
	token, ok := io.Getenv("HARBOR_TOKEN")
	if !ok || token == "" {
		if !io.Interactive() {
			return sealeye.None{}, sealeye.Usagef("there is no terminal to ask for a token; set HARBOR_TOKEN")
		}

		var err error
		if token, err = io.Secret(ctx, "Access token", ""); err != nil {
			return sealeye.None{}, err
		}
	}

	if token == "" {
		return sealeye.None{}, sealeye.Usagef("the token is empty")
	}

	io.Status("got a token of %d characters, and threw it away", utf8.RuneCountInString(token))

	return sealeye.None{}, nil
}
