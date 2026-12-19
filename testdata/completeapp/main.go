// Command completeapp is completed by real shells in the tests.
package main

import (
	"context"
	"fmt"

	"github.com/asphaltbuffet/sealeye"
)

type input struct{ Site, File, Name string }

func main() {
	sealeye.Main(&sealeye.App{Name: "complete-app", Commands: []sealeye.Node{
		&sealeye.Command[input, string]{
			Name: "pick",
			Input: func(b *sealeye.Binder, in *input) {
				b.Flag(&in.Site, "site", "", "a site: where").Suggest(
					func(context.Context, *sealeye.IO) ([]string, error) {
						return []string{"north-pier", "kelp point", "a:b", "$(touch pwned)"}, nil
					})
				b.Flag(&in.File, "file", "", "a file").Files()
				b.Flag(&in.Name, "name", "", "a name")
			},
			Run: func(_ context.Context, _ *sealeye.IO, in input) (string, error) {
				return fmt.Sprintf("RAN %q", in), nil
			},
		},
	}})
}
