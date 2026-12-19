// Command mainapp is run by the tests for Main.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"time"

	"github.com/asphaltbuffet/sealeye"
)

type none = sealeye.None

func command(name string, run func(context.Context, *sealeye.IO) (string, error)) sealeye.Node {
	return &sealeye.Command[none, string]{Name: name, Run: func(ctx context.Context, io *sealeye.IO, _ none) (string, error) {
		return run(ctx, io)
	}}
}

func main() {
	app := &sealeye.App{Name: "demo", EnvPrefix: "DEMO", Commands: []sealeye.Node{
		command("ok", func(_ context.Context, io *sealeye.IO) (string, error) {
			home, _ := io.Getenv("DEMO_HOME")

			return fmt.Sprintf("%s interactive=%v", home, io.Interactive()), nil
		}),
		command("fail", func(context.Context, *sealeye.IO) (string, error) { return "", errors.New("boom") }),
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
	}}

	if os.Getenv("DEMO_BROKEN") != "" {
		app.Commands = append(app.Commands, command("ok", nil), command("", nil))
	}

	sealeye.Main(app)
}
