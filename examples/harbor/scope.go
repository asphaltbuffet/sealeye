package main

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/asphaltbuffet/sealeye"
)

type scopeInput struct {
	Site      string
	ScopeArgs []string
}

type scopeResult struct {
	Site string   `json:"site"`
	Args []string `json:"args"`
}

func (r scopeResult) WriteText(w io.Writer) error {
	line := "pointed the scope at " + r.Site
	if len(r.Args) > 0 {
		line += " with " + strings.Join(r.Args, " ")
	}

	_, err := fmt.Fprintln(w, line)

	return err
}

// newScope pretends to start a spotting scope. Whatever follows -- is for the
// scope, so scope never reads it.
func newScope() *sealeye.Command[scopeInput, scopeResult] {
	return &sealeye.Command[scopeInput, scopeResult]{
		Name:     "scope",
		Short:    "pretend to start a spotting scope",
		Examples: []string{"scope sandbar", "scope kelp-point -- --zoom 8 --night"},
		Input: func(b *sealeye.Binder, in *scopeInput) {
			b.Form(sealeye.Arg(&in.Site, "site", sealeye.OneOf(allSites()...)).Help("where to point it"))
			b.AfterDashes(&in.ScopeArgs, "scope args")
		},
		Run: func(_ context.Context, _ *sealeye.IO, in scopeInput) (scopeResult, error) {
			return scopeResult{Site: in.Site, Args: in.ScopeArgs}, nil
		},
	}
}
