package git

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

var sshRemote = regexp.MustCompile(`^[a-zA-Z0-9._-]+@[a-zA-Z0-9._-]+:(.+)$`)

func CloneFolder(remote string) (string, error) {
	var repoPath string
	if matches := sshRemote.FindStringSubmatch(remote); matches != nil {
		repoPath = matches[1]
	} else {
		parsed, err := url.Parse(remote)
		if err != nil || parsed.Hostname() == "" || (parsed.Scheme != "https" && parsed.Scheme != "http" && parsed.Scheme != "ssh") {
			return "", fmt.Errorf("Enter an HTTP, HTTPS, or SSH repository URL.")
		}
		if _, password := parsed.User.Password(); password || parsed.User != nil && parsed.Scheme != "ssh" {
			return "", fmt.Errorf("Use your Git credential helper instead of credentials in the URL.")
		}
		repoPath = parsed.Path
	}
	name := strings.TrimSuffix(path.Base(strings.TrimRight(repoPath, "/")), ".git")
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "<>:\"/\\|?*") || strings.TrimRight(name, ". ") != name {
		return "", fmt.Errorf("The URL does not contain a usable folder name.")
	}
	for _, r := range name {
		if r < 32 {
			return "", fmt.Errorf("The URL does not contain a usable folder name.")
		}
	}
	return name, nil
}

func Clone(ctx context.Context, remote, parent string) (string, error) {
	name, err := CloneFolder(remote)
	if err != nil {
		return "", err
	}
	target := filepath.Join(parent, name)
	if _, err := os.Lstat(target); err == nil {
		return "", fmt.Errorf("The destination already exists. Choose another parent folder.")
	} else if !os.IsNotExist(err) {
		return "", err
	}
	_, err = run(ctx, parent, "-c", "protocol.allow=never", "-c", "protocol.https.allow=always", "-c", "protocol.http.allow=always", "-c", "protocol.ssh.allow=always", "clone", "--", remote, target)
	if err != nil {
		return "", err
	}
	return Root(ctx, target)
}
