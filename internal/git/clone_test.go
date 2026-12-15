package git

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestCloneIntoTrackedFolder(t *testing.T) {
	ctx := context.Background()
	source := t.TempDir()
	for _, args := range [][]string{
		{"init", "-b", "main"},
		{"-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "initial"},
	} {
		if _, err := run(ctx, source, args...); err != nil {
			t.Fatal(err)
		}
	}
	serve := t.TempDir()
	bare := filepath.Join(serve, "demo.git")
	if _, err := run(ctx, source, "clone", "--bare", source, bare); err != nil {
		t.Fatal(err)
	}
	if _, err := run(ctx, bare, "update-server-info"); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.FileServer(http.Dir(serve)))
	defer server.Close()
	parent := t.TempDir()
	remote := server.URL + "/demo.git"
	got, err := Clone(ctx, remote, parent)
	if err != nil || got != filepath.Join(parent, "demo") {
		t.Fatal(got, err)
	}
	if _, err := os.Stat(filepath.Join(got, ".git")); err != nil {
		t.Fatal(err)
	}
	if _, err := Clone(ctx, remote, parent); err == nil {
		t.Fatal("existing destination accepted")
	}
}

func TestCloneURL(t *testing.T) {
	for _, url := range []string{"https://example.org/team/demo.git", "ssh://git@example.org/team/demo.git", "git@example.org:team/demo.git"} {
		if name, err := CloneFolder(url); err != nil || name != "demo" {
			t.Fatal(name, err)
		}
	}
	for _, url := range []string{"file:///tmp/project", "ext::invalid", "https://user:pass@example.org/project", "https://example.org/%2e%2e.git", "https://example.org/team/a%5cb.git"} {
		if _, err := CloneFolder(url); err == nil {
			t.Fatal("invalid URL accepted", url)
		}
	}
}
