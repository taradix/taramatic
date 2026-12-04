package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
)

// hashLabel is the label that carries a service's fingerprint. Compose
// recreates a container whenever its service definition changes, labels
// included, so a new fingerprint means a recreate.
const hashLabel = "com.taradix.taramatic.config-hash"

// writeOverride writes a compose file that labels each service with its
// fingerprint, and returns its path. JSON is valid YAML, so compose reads it.
func writeOverride(hashes map[string]string) (string, error) {
	services := map[string]any{}
	for name, hash := range hashes {
		services[name] = map[string]any{"labels": map[string]string{hashLabel: hash}}
	}
	content, err := json.MarshalIndent(map[string]any{"services": services}, "", "  ")
	if err != nil {
		return "", err
	}
	file, err := os.CreateTemp("", "taramatic-*.json")
	if err != nil {
		return "", err
	}
	defer file.Close()
	if _, err := file.Write(content); err != nil {
		os.Remove(file.Name())
		return "", err
	}
	return file.Name(), nil
}

// composeArgs returns docker compose's arguments for the project's files.
func composeArgs(files []string, args ...string) []string {
	result := []string{"compose"}
	for _, file := range files {
		result = append(result, "-f", file)
	}
	return append(result, args...)
}

// runningHashes returns the fingerprint label of each service's containers,
// from docker compose ps. A service without containers is left out.
func runningHashes(dir string, files []string) (map[string]string, error) {
	cmd := exec.Command("docker", composeArgs(files, "ps", "--all", "--format", "json")...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("docker compose ps: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return parsePs(out)
}

// parsePs reads docker compose ps --format json, which is one JSON object per
// line in recent versions and a single array in older ones.
func parsePs(out []byte) (map[string]string, error) {
	type container struct {
		Service string
		Labels  string
	}
	var containers []container
	trimmed := bytes.TrimSpace(out)
	if bytes.HasPrefix(trimmed, []byte("[")) {
		if err := json.Unmarshal(trimmed, &containers); err != nil {
			return nil, err
		}
	} else {
		scanner := bufio.NewScanner(bytes.NewReader(trimmed))
		scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for scanner.Scan() {
			if len(bytes.TrimSpace(scanner.Bytes())) == 0 {
				continue
			}
			var c container
			if err := json.Unmarshal(scanner.Bytes(), &c); err != nil {
				return nil, err
			}
			containers = append(containers, c)
		}
		if err := scanner.Err(); err != nil {
			return nil, err
		}
	}

	result := map[string]string{}
	for _, c := range containers {
		hash := ""
		// Labels are "key=value" pairs joined by commas.
		for _, pair := range strings.Split(c.Labels, ",") {
			if key, value, ok := strings.Cut(pair, "="); ok && key == hashLabel {
				hash = value
			}
		}
		result[c.Service] = hash
	}
	return result, nil
}

// change is what a deploy would do to one service's config.
type change struct {
	Service string
	Reason  string
}

// plan compares the wanted fingerprints with the running ones, and returns the
// services a deploy would recreate because of their files, sorted by name.
func plan(wanted, running map[string]string) []change {
	var changes []change
	for service, hash := range wanted {
		current, ok := running[service]
		switch {
		case !ok:
			changes = append(changes, change{service, "not running"})
		case current == "":
			changes = append(changes, change{service, "no fingerprint yet"})
		case current != hash:
			changes = append(changes, change{service, "files changed"})
		}
	}
	for service, hash := range running {
		if _, ok := wanted[service]; !ok && hash != "" {
			changes = append(changes, change{service, "no longer mounts tracked files"})
		}
	}
	sort.Slice(changes, func(i, j int) bool { return changes[i].Service < changes[j].Service })
	return changes
}
