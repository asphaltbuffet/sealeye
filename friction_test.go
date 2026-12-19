package sealeye_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/asphaltbuffet/sealeye"
)

type ruledInput struct {
	Tags    []string
	Timeout *time.Duration
}

func ruledApp() *sealeye.App {
	return oneCommand(func(b *sealeye.Binder, in *ruledInput) {
		b.Flag(&in.Tags, "tag", "", "", sealeye.Each(sealeye.NotEmpty(), sealeye.OneOf("a", "b")))
		b.Flag(&in.Timeout, "timeout", "", "", sealeye.IfSet(sealeye.Min(time.Second)))
	})
}

func TestRulesForListsAndPointers(t *testing.T) {
	t.Parallel()

	got, err := resolve[ruledInput](t, ruledApp(), args("do --tag a --tag b --timeout 2s"))
	if err != nil || !slices.Equal(got.Tags, []string{"a", "b"}) || *got.Timeout != 2*time.Second {
		t.Errorf("got %+v, %v", got, err)
	}

	if got, err = resolve[ruledInput](t, ruledApp(), args("do")); err != nil || got.Timeout != nil {
		t.Errorf("unset: got %+v, %v", got, err)
	}

	_, err = ruledApp().Resolve(t.Context(), args("do --tag a --tag c --timeout 1ms"))
	wantProblems(t, err, `--tag "c" must be one of: a, b`, `--timeout "1ms" must be at least 1s`)

	if help := invoke(t, ruledApp(), args("do --help")).stdout; !strings.Contains(help, "(a, b)") {
		t.Errorf("choices are missing from help:\n%s", help)
	}
}

func TestKeepResult(t *testing.T) {
	t.Parallel()

	boom := errors.New("boom")

	for name, tt := range map[string]struct {
		err            error
		line           string
		code           int
		stdout, stderr string
	}{
		"text":      {sealeye.KeepResult(boom), "do", 1, "result\n", "demo: boom\n"},
		"with code": {sealeye.KeepResult(sealeye.WithCode(4, boom)), "do", 4, "result\n", "demo: boom\n"},
		"code outside": {
			sealeye.WithCode(4, sealeye.KeepResult(boom)), "do", 4, "result\n", "demo: boom\n",
		},
		"json": {
			sealeye.KeepResult(boom), "do --json", 1, "\"result\"\n",
			`{"error":{"code":1,"message":"boom"}}` + "\n",
		},
		"very quiet": {sealeye.KeepResult(boom), "do -qq", 1, "", "demo: boom\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			app := handlerApp(func(context.Context, *sealeye.IO) (string, error) { return "result", tt.err })

			got := invoke(t, app, args(tt.line))
			got.want(t, tt.code, tt.stdout, tt.stderr)

			if got.Value != "result" || !errors.Is(got.Err, boom) {
				t.Errorf("got %v, %v", got.Value, got.Err)
			}
		})
	}

	if sealeye.KeepResult(nil) != nil {
		t.Error("KeepResult(nil) should be nil")
	}
}
