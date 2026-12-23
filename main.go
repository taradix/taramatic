// Command taramatic deploys a docker compose project, recreating only the
// services whose config files changed.
//
// It fingerprints the git-tracked files each service mounts and labels the
// service with that fingerprint, so docker compose up recreates exactly the
// services whose files changed, besides those whose image or definition did.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"time"
)

// version is set at build time by GoReleaser.
var version = "dev"

const usage = `Usage:
  taramatic plan                      List the services a deploy would recreate because their files changed.
  taramatic deploy [up flags...]      Pull, run docker compose up with each service's fingerprint,
                                      remove the project's unused images older than a week, and list the services.
  taramatic undeploy [down flags...]  Run docker compose down.
  taramatic version                   Print the version.

Run it in the project directory. It reads COMPOSE_FILE and .env like docker compose.
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}

	var err error
	switch os.Args[1] {
	case "plan":
		err = runPlan(context.Background())
	case "deploy":
		err = runDeploy(context.Background(), os.Args[2:])
	case "undeploy":
		err = runUndeploy(context.Background(), os.Args[2:])
	case "version":
		fmt.Println(version)
	case "help", "-h", "--help":
		fmt.Print(usage)
	default:
		fmt.Fprintf(os.Stderr, "taramatic: unknown command %q\n\n%s", os.Args[1], usage)
		os.Exit(2)
	}

	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		// docker compose already printed why.
		os.Exit(exitErr.ExitCode())
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "taramatic: %v\n", err)
		os.Exit(1)
	}
}

func runPlan(ctx context.Context) error {
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	project, files, err := loadProject(ctx, dir)
	if err != nil {
		return err
	}
	wanted, err := fingerprints(project)
	if err != nil {
		return err
	}
	running, err := runningHashes(dir, files)
	if err != nil {
		return err
	}
	changes := plan(wanted, running)
	if len(changes) == 0 {
		fmt.Println("No service would be recreated because of its files.")
		return nil
	}
	for _, c := range changes {
		fmt.Printf("%s: %s\n", c.Service, c.Reason)
	}
	return nil
}

func runDeploy(ctx context.Context, upArgs []string) error {
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	project, files, err := loadProject(ctx, dir)
	if err != nil {
		return err
	}
	hashes, err := fingerprints(project)
	if err != nil {
		return err
	}
	override, err := writeOverride(hashes)
	if err != nil {
		return err
	}
	defer os.Remove(override)

	if err := run(ctx, dir, deploySteps(files, override, upArgs)); err != nil {
		return err
	}
	if err := pruneImages(ctx, dir, projectImages(project), time.Now()); err != nil {
		return err
	}
	return run(ctx, dir, [][]string{composeArgs(files, "ps")})
}

// deploySteps returns the docker commands that pull and start the project.
func deploySteps(files []string, override string, upArgs []string) [][]string {
	return [][]string{
		composeArgs(files, "pull", "--quiet"),
		composeArgs(append(files, override), append([]string{"up"}, upArgs...)...),
	}
}

func runUndeploy(ctx context.Context, downArgs []string) error {
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	_, files, err := loadProject(ctx, dir)
	if err != nil {
		return err
	}
	return run(ctx, dir, [][]string{composeArgs(files, append([]string{"down"}, downArgs...)...)})
}

// run runs each docker command in dir, and stops at the first that fails.
func run(ctx context.Context, dir string, steps [][]string) error {
	for _, args := range steps {
		cmd := exec.CommandContext(ctx, "docker", args...)
		cmd.Dir = dir
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return err
		}
	}
	return nil
}
