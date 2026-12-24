package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"

	"github.com/compose-spec/compose-go/v2/types"
)

// pruneAge is how old an image must be before a deploy removes it.
const pruneAge = 168 * time.Hour

// listedImage is a line of docker image ls --format '{{json .}}'.
type listedImage struct {
	Repository string
	Tag        string
	Digest     string
	ID         string
	CreatedAt  string
}

// projectImages returns the images of the project's services.
func projectImages(project *types.Project) []string {
	var images []string
	for _, service := range project.Services {
		if service.Image != "" {
			images = append(images, service.Image)
		}
	}
	sort.Strings(images)
	return images
}

// splitImage splits an image reference into its repository, as docker image
// ls shows it, its tag and its digest.
func splitImage(ref string) (repo, tag, digest string) {
	repo = ref
	if i := strings.Index(repo, "@"); i >= 0 {
		repo, digest = repo[:i], repo[i+1:]
	}
	if i := strings.LastIndex(repo, ":"); i > strings.LastIndex(repo, "/") {
		repo, tag = repo[:i], repo[i+1:]
	}
	repo = strings.TrimPrefix(repo, "docker.io/")
	repo = strings.TrimPrefix(repo, "library/")
	if tag == "" && digest == "" {
		tag = "latest"
	}
	return repo, tag, digest
}

// staleImages returns the references to remove: images in the repositories of
// the current images that no current image names, created before cutoff. A
// current image with a digest names only that digest, which is what compose
// runs.
func staleImages(current []string, listed []listedImage, cutoff time.Time) ([]string, error) {
	keep := map[string]bool{}
	for _, ref := range current {
		repo, tag, digest := splitImage(ref)
		if digest != "" {
			keep[repo+"@"+digest] = true
		} else {
			keep[repo+":"+tag] = true
		}
	}

	var stale []string
	for _, image := range listed {
		created, err := time.Parse("2006-01-02 15:04:05 -0700 MST", image.CreatedAt)
		if err != nil {
			return nil, fmt.Errorf("image %s: %w", image.ID, err)
		}
		byTag := image.Repository + ":" + image.Tag
		byDigest := image.Repository + "@" + image.Digest
		if keep[byTag] || keep[byDigest] || !created.Before(cutoff) {
			continue
		}
		switch {
		case image.Tag != "<none>":
			stale = append(stale, byTag)
		case image.Digest != "<none>":
			stale = append(stale, byDigest)
		default:
			stale = append(stale, image.ID)
		}
	}
	return stale, nil
}

// listImages lists the local images of the repositories of images.
func listImages(ctx context.Context, images []string) ([]listedImage, error) {
	args := []string{"image", "ls", "--digests", "--no-trunc", "--format", "{{json .}}"}
	seen := map[string]bool{}
	for _, ref := range images {
		repo, _, _ := splitImage(ref)
		if !seen[repo] {
			seen[repo] = true
			args = append(args, "--filter", "reference="+repo)
		}
	}
	out, err := exec.CommandContext(ctx, "docker", args...).Output()
	if err != nil {
		return nil, err
	}

	var listed []listedImage
	scanner := bufio.NewScanner(bytes.NewReader(out))
	for scanner.Scan() {
		var image listedImage
		if err := json.Unmarshal(scanner.Bytes(), &image); err != nil {
			return nil, err
		}
		listed = append(listed, image)
	}
	return listed, scanner.Err()
}

// pruneImages removes the project's stale images. Docker refuses to remove an
// image a container uses, and a failed removal doesn't fail the deploy.
func pruneImages(ctx context.Context, dir string, images []string, now time.Time) error {
	if len(images) == 0 {
		return nil
	}
	listed, err := listImages(ctx, images)
	if err != nil {
		return err
	}
	stale, err := staleImages(images, listed, now.Add(-pruneAge))
	if err != nil || len(stale) == 0 {
		return err
	}
	if err := run(ctx, dir, [][]string{append([]string{"image", "rm"}, stale...)}); err != nil {
		fmt.Fprintf(os.Stderr, "taramatic: some images were not removed: %v\n", err)
	}
	return nil
}
