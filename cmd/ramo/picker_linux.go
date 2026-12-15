package main

import (
	"os/exec"
	"strings"
)

func choose() (string, error) {
	out, err := exec.Command("zenity", "--file-selection", "--directory", "--title=Open Git repository").Output()
	if e, ok := err.(*exec.ExitError); ok && e.ExitCode() == 1 {
		return "", nil
	}
	return strings.TrimSuffix(string(out), "\n"), err
}
