package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/compose-spec/compose-go/v2/cli"
	"github.com/compose-spec/compose-go/v2/types"
)

// loadProject loads the compose project in dir the way docker compose does:
// with the OS environment, .env, COMPOSE_FILE and the default file names.
// It also returns the compose files, to pass to docker compose with -f.
func loadProject(ctx context.Context, dir string) (*types.Project, []string, error) {
	opts, err := cli.NewProjectOptions(nil,
		cli.WithWorkingDirectory(dir),
		cli.WithOsEnv,
		cli.WithEnvFiles(),
		cli.WithDotEnv,
		cli.WithConfigFileEnv,
		cli.WithDefaultConfigPath,
	)
	if err != nil {
		return nil, nil, err
	}
	project, err := opts.LoadProject(ctx)
	if err != nil {
		return nil, nil, err
	}
	return project, opts.ConfigPaths, nil
}

// fingerprints hashes, for each service, the git-tracked files it mounts from
// the project directory, as bind mounts or configs. Services that mount none
// are left out.
func fingerprints(project *types.Project) (map[string]string, error) {
	tracked, err := gitTracked(project.WorkingDir)
	if err != nil {
		return nil, err
	}

	result := map[string]string{}
	for name, service := range project.Services {
		var sources []string
		for _, volume := range service.Volumes {
			if volume.Type == types.VolumeTypeBind && within(project.WorkingDir, volume.Source) {
				sources = append(sources, volume.Source)
			}
		}
		for _, ref := range service.Configs {
			config, ok := project.Configs[ref.Source]
			if ok && config.File != "" && within(project.WorkingDir, config.File) {
				sources = append(sources, config.File)
			}
		}
		if len(sources) == 0 {
			continue
		}

		sort.Strings(sources)
		hash := sha256.New()
		for _, source := range sources {
			if err := hashSource(hash, project.WorkingDir, source, tracked); err != nil {
				return nil, err
			}
		}
		result[name] = hex.EncodeToString(hash.Sum(nil))
	}
	return result, nil
}

// hashSource writes the path and contents of each tracked file under source,
// in lexical order. Untracked files, like data the service writes, are skipped
// so they don't recreate the service on every deploy.
func hashSource(hash io.Writer, root, source string, tracked map[string]bool) error {
	return filepath.WalkDir(source, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) && path == source {
				rel, _ := filepath.Rel(root, source)
				fmt.Fprintf(hash, "missing\x00%s\x00", rel)
				return nil
			}
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if entry.IsDir() || !tracked[rel] {
			return nil
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			// Git tracks a symlink as its target, so hash that.
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			fmt.Fprintf(hash, "%s\x00link\x00%s\x00", rel, target)
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		fmt.Fprintf(hash, "%s\x00%d\x00", rel, len(content))
		_, err = hash.Write(content)
		return err
	})
}

// gitTracked returns the files git tracks in dir, submodules included,
// relative to dir.
func gitTracked(dir string) (map[string]bool, error) {
	cmd := exec.Command("git", "ls-files", "-z", "--recurse-submodules")
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("listing the files git tracks in %s: %w: %s", dir, err, strings.TrimSpace(stderr.String()))
	}
	tracked := map[string]bool{}
	for _, file := range strings.Split(string(out), "\x00") {
		if file != "" {
			tracked[filepath.FromSlash(file)] = true
		}
	}
	return tracked, nil
}

// within reports whether path is inside dir.
func within(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
