package sealeyetest

import (
	"fmt"
	"regexp"
	"strconv"

	"github.com/asphaltbuffet/sealeye"
)

// marks is a look that wraps text in escape codes which no terminal knows. They
// become visible after the run, so that a table can ignore them as it ignores
// real ones.
type marks struct{ sealeye.UI }

func (marks) Style(role sealeye.Role, text string) string {
	return fmt.Sprintf("\x1b[%d;900m%s\x1b[901m", role, text)
}

// withMarks returns a copy of app that uses marks, if it has a look at all.
func withMarks(app *sealeye.App) *sealeye.App {
	if app.UI == nil {
		return app
	}

	marked := *app
	marked.UI = marks{app.UI}

	return &marked
}

var mark = regexp.MustCompile(`\x1b\[(\d+);900m|\x1b\[901m`)

func showMarks(text string) string {
	names := map[string]string{
		strconv.Itoa(int(sealeye.RoleHeading)): "heading",
		strconv.Itoa(int(sealeye.RoleName)):    "name",
		strconv.Itoa(int(sealeye.RoleMuted)):   "muted",
		strconv.Itoa(int(sealeye.RoleWarning)): "warning",
		strconv.Itoa(int(sealeye.RoleError)):   "error",
		strconv.Itoa(int(sealeye.RoleGood)):    "good",
	}

	return mark.ReplaceAllStringFunc(text, func(code string) string {
		role := mark.FindStringSubmatch(code)[1]
		if role == "" {
			return "»"
		}

		return "«" + names[role] + ":"
	})
}
