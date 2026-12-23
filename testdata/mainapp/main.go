// Command mainapp is run by the tests for Main.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/asphaltbuffet/sealeye"
	"github.com/asphaltbuffet/sealeye/charmui"
)

type none = sealeye.None

func command(name string, run func(context.Context, *sealeye.IO) (string, error)) sealeye.CommandOrGroup {
	return &sealeye.Command[none, string]{Name: name, Run: func(ctx context.Context, io *sealeye.IO, _ none) (string, error) {
		return run(ctx, io)
	}}
}

func main() {
	app := &sealeye.App{Name: "demo", EnvPrefix: "DEMO", Commands: sealeye.Commands{
		command("ok", func(_ context.Context, io *sealeye.IO) (string, error) {
			home, _ := io.Getenv("DEMO_HOME")

			return fmt.Sprintf("%s interactive=%v", home, io.Interactive()), nil
		}),
		command("fail", func(context.Context, *sealeye.IO) (string, error) { return "", errors.New("boom") }),
		command("files", func(_ context.Context, io *sealeye.IO) (string, error) {
			if err := io.Files.MkdirAll("sub/dir", 0o750); err != nil {
				return "", err
			}

			for _, name := range []string{"sub/dir/out.txt", "scratch.txt"} {
				w, err := io.Files.Create(name, 0o600)
				if err != nil {
					return "", err
				}

				if _, err = fmt.Fprint(w, "hi"); err != nil {
					return "", err
				}

				if err = w.Close(); err != nil {
					return "", err
				}
			}

			if err := io.Files.Remove("scratch.txt"); err != nil {
				return "", err
			}

			info, err := io.Files.Stat("sub/dir/out.txt")
			if err != nil {
				return "", err
			}

			return fmt.Sprintf("%s %d", info.Name(), info.Size()), nil
		}),
		command("wait", func(ctx context.Context, io *sealeye.IO) (string, error) {
			fmt.Fprintln(io.Out, "ready")
			<-ctx.Done()

			return "", ctx.Err()
		}),
		command("child", func(ctx context.Context, io *sealeye.IO) (string, error) {
			cmd := exec.CommandContext(ctx, "sleep", "20")
			if err := cmd.Start(); err != nil {
				return "", err
			}

			fmt.Fprintln(io.Out, "ready")

			return "", cmd.Wait()
		}),
		command("ignore", func(ctx context.Context, io *sealeye.IO) (string, error) {
			fmt.Fprintln(io.Out, "ready")
			<-ctx.Done()
			fmt.Fprintln(io.Out, "ignoring")
			time.Sleep(time.Minute)

			return "", nil
		}),
		command("load", func(ctx context.Context, io *sealeye.IO) (string, error) {
			return "result", io.Do(ctx, "Loading", func(context.Context, *sealeye.Task) error {
				time.Sleep(350 * time.Millisecond)

				return nil
			})
		}),
		command("load-until-cancelled", func(ctx context.Context, io *sealeye.IO) (string, error) {
			return "", io.Do(ctx, "Loading", func(ctx context.Context, _ *sealeye.Task) error {
				<-ctx.Done()

				return ctx.Err()
			})
		}),
		command("load-long-label", func(ctx context.Context, io *sealeye.IO) (string, error) {
			return "", io.Do(ctx, strings.Repeat("long ", 30), func(ctx context.Context, _ *sealeye.Task) error {
				<-ctx.Done()

				return ctx.Err()
			})
		}),
		command("load-forever", func(ctx context.Context, io *sealeye.IO) (string, error) {
			return "", io.Do(ctx, "Loading", func(ctx context.Context, _ *sealeye.Task) error {
				<-ctx.Done()
				io.Status("ignoring")
				time.Sleep(time.Minute)

				return nil
			})
		}),
		command("load-secret", func(ctx context.Context, io *sealeye.IO) (string, error) {
			secret := ""

			err := io.Do(ctx, "Loading", func(ctx context.Context, _ *sealeye.Task) error {
				time.Sleep(150 * time.Millisecond)

				var err error
				secret, err = io.Secret(ctx, "Token", "")
				time.Sleep(250 * time.Millisecond)

				return err
			})

			return fmt.Sprintf("%d characters", len(secret)), err
		}),
	}}

	app.UI = charmui.New()

	if os.Getenv("DEMO_BROKEN") != "" {
		app.Commands = append(app.Commands, command("ok", nil), command("", nil))
	}

	sealeye.Main(app)
}
