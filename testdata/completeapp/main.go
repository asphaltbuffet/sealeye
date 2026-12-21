// Command completeapp is completed by real shells in the tests.
package main

import (
	"context"
	"fmt"

	"github.com/asphaltbuffet/sealeye"
)

type input struct{ Site, File, Name string }

func main() {
	sealeye.Main(&sealeye.App{Name: "complete-app", Commands: sealeye.Commands{
		&sealeye.Command[input, string]{
			Name: "pick",
			Input: func(b *sealeye.Binder, in *input) {
				b.Flag(&in.Site, "site", "", "a site: where").Suggest(
					func(context.Context, *sealeye.IO) ([]sealeye.Suggestion, error) {
						return []sealeye.Suggestion{
							{Value: "north-pier", Help: "the main pier"}, {Value: "kelp point"}, {Value: "a:b"},
							{Value: "$(touch pwned)"}, {Value: "w'$(touch pwned)'w"},
						}, nil
					})
				b.Flag(&in.Name, "name", "", "a name")
				b.Flag(new(string), "noisy", "", "").Suggest(
					func(context.Context, *sealeye.IO) ([]sealeye.Suggestion, error) {
						fmt.Println("leak me")

						return []sealeye.Suggestion{{Value: "value"}}, nil
					})
				b.Flag(&in.File, "file", "", "a file").Files()
			},
			Run: func(_ context.Context, _ *sealeye.IO, in input) (string, error) {
				return fmt.Sprintf("RAN %q", in), nil
			},
		},
	}})
}
