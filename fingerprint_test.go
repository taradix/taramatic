package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const testCompose = `name: demo
services:
  prometheus:
    image: prom/prometheus
    volumes:
      - ./prometheus:/etc/prometheus:ro
      - prometheus-data:/prometheus
  nginx:
    image: nginx
    volumes:
      - ./nginx/default.conf:/etc/nginx/conf.d/default.conf:ro
      - /var/run/docker.sock:/var/run/docker.sock:ro
    configs:
      - source: banner
        target: /etc/banner
  worker:
    image: alpine
    volumes:
      - ./data:/data
  plain:
    image: alpine
configs:
  banner:
    file: ./banner.txt
volumes:
  prometheus-data:
`

// newProject writes a compose project into a fresh git repo, commits its
// files, and returns its directory.
func newProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"compose.yml":               testCompose,
		"prometheus/prometheus.yml": "scrape_configs: []\n",
		"prometheus/rules/a.yml":    "groups: []\n",
		"nginx/default.conf":        "server {}\n",
		"banner.txt":                "hello\n",
		"data/.gitkeep":             "",
	}
	for name, content := range files {
		write(t, dir, name, content)
	}
	for _, args := range [][]string{
		{"init", "-q"},
		{"add", "."},
		{"-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "-q", "-m", "init"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	return dir
}

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func fingerprintsOf(t *testing.T, dir string) map[string]string {
	t.Helper()
	t.Chdir(dir)
	project, _, err := loadProject(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	hashes, err := fingerprints(project)
	if err != nil {
		t.Fatal(err)
	}
	return hashes
}

func TestFingerprintsCoverServicesWithTrackedMounts(t *testing.T) {
	hashes := fingerprintsOf(t, newProject(t))

	for _, service := range []string{"prometheus", "nginx", "worker"} {
		if hashes[service] == "" {
			t.Errorf("%s has no fingerprint", service)
		}
	}
	if _, ok := hashes["plain"]; ok {
		t.Errorf("plain mounts nothing but has a fingerprint")
	}
}

func TestFingerprintsAreStable(t *testing.T) {
	dir := newProject(t)
	first := fingerprintsOf(t, dir)
	second := fingerprintsOf(t, dir)

	for service, hash := range first {
		if second[service] != hash {
			t.Errorf("%s: %s, then %s", service, hash, second[service])
		}
	}
}

func TestChangingAFileChangesOnlyItsService(t *testing.T) {
	cases := map[string]string{
		"prometheus/rules/a.yml": "prometheus", // a file deep in a mounted directory
		"nginx/default.conf":     "nginx",      // a file mounted on its own
		"banner.txt":             "nginx",      // a file used as a config
	}
	for file, service := range cases {
		t.Run(file, func(t *testing.T) {
			dir := newProject(t)
			before := fingerprintsOf(t, dir)
			write(t, dir, file, "changed\n")
			after := fingerprintsOf(t, dir)

			for name := range before {
				changed := before[name] != after[name]
				if changed != (name == service) {
					t.Errorf("%s: changed=%v after editing %s", name, changed, file)
				}
			}
		})
	}
}

func TestUntrackedFilesAreIgnored(t *testing.T) {
	dir := newProject(t)
	before := fingerprintsOf(t, dir)
	write(t, dir, "data/written-by-the-service.db", "rows\n")
	write(t, dir, "prometheus/scratch.tmp", "notes\n")
	after := fingerprintsOf(t, dir)

	for _, service := range []string{"worker", "prometheus"} {
		if before[service] != after[service] {
			t.Errorf("%s changed because of an untracked file", service)
		}
	}
}

func TestWithin(t *testing.T) {
	cases := []struct {
		path string
		want bool
	}{
		{"/repo/prometheus", true},
		{"/repo", true},
		{"/repo-other/file", false},
		{"/var/run/docker.sock", false},
		{"/repo/../etc", false},
	}
	for _, c := range cases {
		if got := within("/repo", c.path); got != c.want {
			t.Errorf("within(/repo, %s) = %v, want %v", c.path, got, c.want)
		}
	}
}
