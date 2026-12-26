package main

import (
	"context"
	"fmt"
	"io/fs"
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

func share(_ context.Context, io *sealeye.IO, in shareInput) (string, error) {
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
		photos, err := countPhotos(io.Files, string(in.Attach))
		if err != nil {
			return "", err
		}

		plural := "s"
		if photos == 1 {
			plural = ""
		}

		text += fmt.Sprintf(" with %d photo%s from %s", photos, plural, in.Attach)
	}

	if len(in.Headers) > 0 {
		text += " with " + strings.Join(headerList(in.Headers), ", ")
	}

	return text, nil
}

// countPhotos counts the photos in a directory. Harbor takes every entry that
// isn't a directory to be one.
func countPhotos(files sealeye.Files, path string) (int, error) {
	f, err := files.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	dir, ok := f.(fs.ReadDirFile)
	if !ok {
		return 0, fmt.Errorf("%s can't be listed", path)
	}

	entries, err := dir.ReadDir(-1)
	if err != nil {
		return 0, err
	}

	photos := 0

	for _, entry := range entries {
		if !entry.IsDir() {
			photos++
		}
	}

	return photos, nil
}

// headerList lists the headers as name=value, in name order.
func headerList(headers map[string]string) []string {
	list := make([]string, 0, len(headers))
	for _, name := range slices.Sorted(maps.Keys(headers)) {
		list = append(list, name+"="+headers[name])
	}

	return list
}
