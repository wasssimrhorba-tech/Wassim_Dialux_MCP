// Package desktop contains the Windows DIALux process and native-host integration.
package desktop

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
	"unicode/utf16"
)

type Desktop struct{ Executable string }
type Process struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	WindowTitle string `json:"window_title"`
}
type Status struct {
	Platform    string    `json:"platform"`
	Installed   bool      `json:"installed"`
	Executable  string    `json:"executable,omitempty"`
	FileVersion string    `json:"file_version,omitempty"`
	Processes   []Process `json:"processes"`
	Limitations []string  `json:"limitations"`
}

func (d Desktop) executable() string {
	if d.Executable != "" {
		return d.Executable
	}
	for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)"} {
		if base := os.Getenv(env); base != "" {
			p := filepath.Join(base, "DIAL GmbH", "DIALux", "DIALux.exe")
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p
			}
		}
	}
	return ""
}
func (d Desktop) Status(ctx context.Context) (Status, error) {
	out := Status{Platform: runtime.GOOS, Processes: []Process{}, Limitations: []string{
		"Status reports process metadata only; use dialux_session_start and dialux_session_call to operate actual evo modules.",
		"Session calls run inside the dedicated original application; native preparation/readback/rendering helpers use separate original-assembly hosts.",
	}}
	if runtime.GOOS != "windows" {
		out.Limitations = append(out.Limitations, "This DIALux MCP project requires Windows.")
		return out, nil
	}
	out.Executable = d.executable()
	if out.Executable != "" {
		st, err := os.Stat(out.Executable)
		out.Installed = err == nil && !st.IsDir()
	}
	script := `$ErrorActionPreference='Stop'; [Console]::OutputEncoding=[System.Text.UTF8Encoding]::new($false); $items=@(Get-Process -Name DIALux,DIALux_x64 -ErrorAction SilentlyContinue | ForEach-Object { @{id=$_.Id;name=$_.ProcessName;window_title=$_.MainWindowTitle} }); $version=''; if ($env:DIALUX_MCP_EXE -and (Test-Path -LiteralPath $env:DIALUX_MCP_EXE)) { $version=[System.Diagnostics.FileVersionInfo]::GetVersionInfo($env:DIALUX_MCP_EXE).FileVersion }; @{processes=$items;file_version=$version} | ConvertTo-Json -Depth 4 -Compress`
	encoded := utf16.Encode([]rune(script))
	buf := make([]byte, 2*len(encoded))
	for i, c := range encoded {
		binary.LittleEndian.PutUint16(buf[2*i:], c)
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-EncodedCommand", base64.StdEncoding.EncodeToString(buf))
	cmd.Env = append(os.Environ(), "DIALUX_MCP_EXE="+out.Executable)
	data, err := cmd.Output()
	if err != nil {
		return out, fmt.Errorf("reading Windows DIALux process status: %w", err)
	}
	var live struct {
		Processes   []Process `json:"processes"`
		FileVersion string    `json:"file_version"`
	}
	if err := json.Unmarshal(data, &live); err != nil {
		return out, fmt.Errorf("decoding Windows DIALux status: %w", err)
	}
	out.Processes = live.Processes
	out.FileVersion = live.FileVersion
	return out, nil
}
