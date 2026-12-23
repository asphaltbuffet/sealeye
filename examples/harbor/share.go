package main

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/asphaltbuffet/sealeye"
)

// The attachment sizes that share accepts and starts with.
const (
	smallestAttachment sealeye.Bytes = 1_000
	largestAttachment  sealeye.Bytes = 25_000_000
	usualAttachment    sealeye.Bytes = 10_000_000
)

type shareInput struct {
	Email, Webhook string
	User, Password string
	Headers        map[string]string
	Insecure       bool
	MaxSize        sealeye.Bytes
	Attach         sealeye.Path
}

func newShare() *sealeye.Command[shareInput, string] {
	return &sealeye.Command[shareInput, string]{
		Name:  "share",
		Short: "pretend to share the sightings",
		Examples: []string{
			"share --email me@example.org",
			"share --webhook https://example.org/hook --user ann --password secret",
		},
		Input: func(b *sealeye.Binder, in *shareInput) {
			in.MaxSize = usualAttachment
			b.Flag(&in.Email, "email", "", "where to send them by email").Alias("to")
			b.Flag(&in.Webhook, "webhook", "", "where to post them").Renamed("url")
			b.Flag(&in.User, "user", "", "the webhook's user")
			b.Flag(&in.Password, "password", "", "the webhook's password").Env("HARBOR_PASSWORD")
			b.Flag(&in.Headers, "header", "", "a header to send with the webhook, as name=value; can be repeated").
				Env("HARBOR_HEADERS")
			b.Flag(&in.Insecure, "insecure", "", "allow a webhook over http").Deprecated("webhooks must use https")
			b.Flag(&in.MaxSize, "max-size", "", "the largest attachment to send",
				sealeye.Range(smallestAttachment, largestAttachment))
			b.Flag(&in.Attach, "attach", "", "a directory of photos to send with them", sealeye.Dir())
			b.AtLeastOne("email", "webhook")
			b.Together("user", "password")
		},
		Run: share,
	}
}

func share(_ context.Context, _ *sealeye.IO, in shareInput) (string, error) {
	text := "shared the sightings with "

	for _, where := range []string{in.Email, in.Webhook} {
		if where == "" {
			continue
		}

		if text != "shared the sightings with " {
			text += " and "
		}

		text += where
	}

	if in.User != "" {
		text += " as " + in.User
	}

	if in.Attach != "" {
		text += " with the photos in " + string(in.Attach)
	}

	if len(in.Headers) > 0 {
		text += " with " + strings.Join(headerList(in.Headers), ", ")
	}

	return text, nil
}

// headerList lists the headers as name=value, in name order.
func headerList(headers map[string]string) []string {
	list := make([]string, 0, len(headers))
	for _, name := range slices.Sorted(maps.Keys(headers)) {
		list = append(list, name+"="+headers[name])
	}

	return list
}
