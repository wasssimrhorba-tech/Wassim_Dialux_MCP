// Windows x64 bootstrapper for the previously signed WinForms installer.
package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"

	"golang.org/x/sys/windows"
)

func message(text string, quiet, failed bool) {
	if quiet {
		fmt.Fprintln(os.Stderr, text)
		return
	}
	title, _ := windows.UTF16PtrFromString("Wassim DIALux MCP Setup")
	body, _ := windows.UTF16PtrFromString(text)
	flag := uint32(windows.MB_ICONINFORMATION)
	if failed {
		flag = windows.MB_ICONERROR
	}
	_, _ = windows.MessageBox(0, body, title, flag|windows.MB_OK)
}

// Hold a read-only handle that denies writes and deletion from the moment we
// check the staged file until the child exits. No shell or PATH lookup.
func launch(dir, path string, args []string) (int, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 1, err
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return 1, err
	}
	f := os.NewFile(uintptr(h), path)
	defer f.Close()
	digest := sha256.New()
	if _, err := io.Copy(digest, f); err != nil {
		return 1, err
	}
	if fmt.Sprintf("%x", digest.Sum(nil)) != setupHash {
		return 1, errors.New("staged file does not match the verified installer")
	}

	cmd := exec.Command(path, args...)
	cmd.Dir = dir
	if slices.Contains(args, "--quiet") {
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	}
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return exit.ExitCode(), nil
		}
		return 1, err
	}
	return 0, nil
}

func startSetup(args []string) (int, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return 1, err
	}
	if !filepath.IsAbs(base) || len(filepath.VolumeName(base)) != 2 {
		return 1, errors.New("a local user profile is required")
	}
	dir, err := os.MkdirTemp(base, "Wassim-DIALux-Setup-")
	if err != nil {
		return 1, err
	}
	defer os.Remove(dir) // never recursively remove a user directory
	dirName, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return 1, err
	}
	guard, err := windows.CreateFile(dirName, windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return 1, err
	}
	defer windows.CloseHandle(guard)
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(guard, &info); err != nil {
		return 1, err
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return 1, errors.New("unexpected link in setup directory")
	}

	path := filepath.Join(dir, "setup.exe")
	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return 1, err
	}
	defer os.Remove(path)
	_, writeErr := out.Write(setup)
	closeErr := out.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return 1, err
	}
	return launch(dir, path, args)
}

func run(args []string) int {
	quiet := slices.Contains(args, "--quiet")
	if err := verifyRelease(); err != nil {
		text := "Sigstore verification failed. Setup did not start. Download a fresh copy from the official Wassim_Dialux_MCP release."
		if quiet {
			text += "\n" + err.Error()
		}
		message(text, quiet, true)
		return 5
	}
	if slices.Contains(args, "--verify-only") {
		for _, arg := range args {
			if arg != "--verify-only" && arg != "--quiet" {
				return 64
			}
		}
		message("Sigstore verified the embedded DIALux MCP setup, signing workflow and timestamp. No installation was requested.", quiet, false)
		return 0
	}
	if quiet {
		fmt.Fprintln(os.Stdout, "Sigstore verified the embedded DIALux MCP setup.")
	}
	code, err := startSetup(args)
	if err != nil {
		message("Could not start the verified installer.\n"+err.Error(), quiet, true)
	}
	return code
}

func main() { os.Exit(run(os.Args[1:])) }
