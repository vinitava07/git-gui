package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

func choose() (string, error) {
	const script = `[Console]::OutputEncoding=[System.Text.Encoding]::UTF8
Add-Type -AssemblyName System.Windows.Forms
$d=New-Object System.Windows.Forms.FolderBrowserDialog
$d.Description='Open Git repository'
$d.ShowNewFolderButton=$false
if ($d.ShowDialog() -eq 'OK') {[Console]::Write($d.SelectedPath)}`
	cmd := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-STA", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.Output()
	return string(out), err
}
