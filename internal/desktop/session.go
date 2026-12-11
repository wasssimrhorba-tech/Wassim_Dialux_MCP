package desktop

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// NativeSessionCall addresses real objects in a dedicated running evo process.
type NativeSessionCall struct {
	PID              int      `json:"pid" jsonschema:"Actual evo PID returned by dialux_session_start"`
	Operation        string   `json:"operation" jsonschema:"ping, status, describe, get, set, invoke, construct, screenshot, or export_report"`
	Path             string   `json:"path,omitempty" jsonschema:"Native root/property chain, such as project_manager.Project or @1.Property. Invoke uses the final segment as method name"`
	Arguments        []any    `json:"arguments,omitempty" jsonschema:"Original CLR method or constructor arguments; use {\"$ref\":\"@1\"} for an inspected native object"`
	Value            any      `json:"value,omitempty" jsonschema:"Original property or field value for set"`
	ParameterTypes   []string `json:"parameter_types,omitempty" jsonschema:"Exact full CLR parameter type names to select an overload"`
	TypeName         string   `json:"type_name,omitempty" jsonschema:"Full original vendor CLR type for construct or static invoke"`
	Transaction      bool     `json:"transaction,omitempty" jsonschema:"Execute mutation inside the original DIALux project transaction"`
	OutputPath       string   `json:"output_path,omitempty" jsonschema:"New PNG for screenshot or new PDF for export_report"`
	Width            int      `json:"width,omitempty" jsonschema:"Original screenshot width, 64..8192; default 1600"`
	Height           int      `json:"height,omitempty" jsonschema:"Original screenshot height, 64..8192; default 1000; maximum 32 million pixels"`
	ReportMode       string   `json:"report_mode,omitempty" jsonschema:"Optional original native ReportMode enum name"`
	SnapshotOffset   int      `json:"offset,omitempty"`
	SnapshotLimit    int      `json:"limit,omitempty"`
	RoomID           int64    `json:"-"`
	ProfileReference string   `json:"-"`
	TimeoutSeconds   int      `json:"timeout_seconds,omitempty" jsonschema:"IPC deadline 1..240 seconds, default 60. A timeout does not undo a native operation"`
}

func (d Desktop) StartNativeSession(ctx context.Context, root, project string, startupSeconds int) (map[string]any, error) {
	if startupSeconds == 0 {
		startupSeconds = 120
	}
	if startupSeconds < 1 || startupSeconds > 240 {
		return nil, errors.New("startup_timeout_seconds must be 1..240")
	}
	if runtime.GOOS != "windows" {
		return nil, errors.New("in-process DIALux sessions require Windows")
	}
	exe := d.executable()
	if exe == "" {
		return nil, errors.New("DIALux installation was not found; configure --dialux-path")
	}
	actual := filepath.Join(filepath.Dir(exe), "DIALux_x64.exe")
	if st, err := os.Stat(actual); err != nil || !st.Mode().IsRegular() {
		return nil, errors.New("the installed original DIALux_x64.exe is required")
	}
	hook, err := filepath.Abs(filepath.Join(root, "bin", "dialux-session", "DialuxSessionBridge.dll"))
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(hook); err != nil {
		return nil, fmt.Errorf("build native-session/DialuxSessionBridge.csproj into bin/dialux-session: %w", err)
	}
	args := []string{}
	if strings.TrimSpace(project) != "" {
		if !filepath.IsAbs(project) {
			project = filepath.Join(root, project)
		}
		project, err = filepath.Abs(project)
		if err != nil {
			return nil, err
		}
		st, err := os.Stat(project)
		if err != nil {
			return nil, err
		}
		if !st.Mode().IsRegular() || !strings.EqualFold(filepath.Ext(project), ".evo") {
			return nil, errors.New("session path must be an existing regular EVO project")
		}
		args = append(args, project)
	}
	work, err := os.MkdirTemp("", "dialux-mcp-session-")
	if err != nil {
		return nil, err
	}
	diagnostic := filepath.Join(work, "startup.json")
	log, err := os.Create(filepath.Join(work, "application.log"))
	if err != nil {
		return nil, err
	}
	defer log.Close()
	cmd := exec.Command(actual, args...)
	cmd.Dir = filepath.Dir(actual)
	cmd.Stdout, cmd.Stderr = log, log
	cmd.Env = append([]string{}, os.Environ()...)
	existing := os.Getenv("DOTNET_STARTUP_HOOKS")
	if existing != "" {
		hook = existing + string(os.PathListSeparator) + hook
	}
	for _, item := range []struct{ key, value string }{{"DOTNET_STARTUP_HOOKS", hook}, {"DIALUX_MCP_SESSION_STATUS", diagnostic}} {
		prefix := item.key + "="
		filtered := cmd.Env[:0]
		for _, entry := range cmd.Env {
			if !strings.EqualFold(strings.SplitN(entry, "=", 2)[0], item.key) {
				filtered = append(filtered, entry)
			}
		}
		cmd.Env = append(filtered, prefix+item.value)
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	pid := cmd.Process.Pid
	exited := make(chan error, 1)
	go func() {
		exitErr := cmd.Wait()
		event := map[string]any{"pid": pid, "exit_code": cmd.ProcessState.ExitCode(), "utc": time.Now().UTC()}
		if exitErr != nil {
			event["error"] = exitErr.Error()
		}
		data, marshalErr := json.Marshal(event)
		if marshalErr == nil {
			_ = os.WriteFile(filepath.Join(work, "process-exit.json"), data, 0600)
		}
		exited <- exitErr
	}()
	readyCtx, cancel := context.WithTimeout(ctx, time.Duration(startupSeconds)*time.Second)
	defer cancel()
	timer := time.NewTicker(500 * time.Millisecond)
	defer timer.Stop()
	var lastError error
	for {
		callCtx, callCancel := context.WithTimeout(readyCtx, 2*time.Second)
		state, callErr := d.CallNativeSession(callCtx, root, NativeSessionCall{PID: pid, Operation: "ping", TimeoutSeconds: 2})
		callCancel()
		if callErr == nil {
			result, _ := state["result"].(map[string]any)
			ready := result["modules_initialized"] == true
			if ready && project != "" {
				loadedPath, _ := result["project_path"].(string)
				ready = result["project_ready"] == true && strings.EqualFold(filepath.Clean(loadedPath), filepath.Clean(project))
				if ready {
					loaded, loadErr := d.CallNativeSession(readyCtx, root, NativeSessionCall{PID: pid, Operation: "get", Path: "project_manager.Project", TimeoutSeconds: 3})
					ready = loadErr == nil && loaded["result"] != nil
					if ready {
						state["can_start_new_command"] = true
						state["native_project"] = loaded["result"]
					} else if loadErr != nil {
						lastError = loadErr
					}
				} else {
					lastError = errors.New("DIALux has not yet reported the requested project ready with stable geometry")
				}
			}
			if ready {
				state["project_loaded"] = project != ""
				state["execution_context"] = "running_evo_process"
				state["executable"] = actual
				state["source_project"] = project
				state["startup_status_path"] = diagnostic
				state["application_log_path"] = filepath.Join(work, "application.log")
				state["affects_prior_desktop_instances"] = false
				return state, nil
			}
		} else {
			lastError = callErr
		}
		select {
		case exitErr := <-exited:
			return nil, fmt.Errorf("original evo PID %d exited before native API readiness: %v; process exit and startup diagnostics: %s", pid, exitErr, work)
		case <-readyCtx.Done():
			return nil, fmt.Errorf("evo PID %d was launched but its native API was not ready: %v; last IPC error: %v; startup diagnostics: %s; inspect this PID before launching another session", pid, readyCtx.Err(), lastError, diagnostic)
		case <-timer.C:
		}
	}
}

func (d Desktop) CallNativeSession(ctx context.Context, root string, in NativeSessionCall) (map[string]any, error) {
	if in.PID <= 0 {
		return nil, errors.New("pid must identify a started native evo session")
	}
	switch in.Operation {
	case "ping", "status", "describe", "get", "set", "invoke", "construct", "screenshot", "export_report", "project_snapshot", "set_room_profile", "show_room_results":
	default:
		return nil, errors.New("unsupported native session operation")
	}
	if in.TimeoutSeconds == 0 {
		in.TimeoutSeconds = 60
	}
	if in.TimeoutSeconds < 1 || in.TimeoutSeconds > 240 {
		return nil, errors.New("timeout_seconds must be 1..240")
	}
	if in.OutputPath != "" && !filepath.IsAbs(in.OutputPath) {
		in.OutputPath = filepath.Join(root, in.OutputPath)
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(in.TimeoutSeconds)*time.Second)
	defer cancel()
	pipe := `\\.\pipe\dialux-mcp-session-` + strconv.Itoa(in.PID)
	conn, err := dialNativeSessionPipe(ctx, pipe)
	if err != nil {
		return nil, fmt.Errorf("connecting to actual evo PID %d: %w", in.PID, err)
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		if err := conn.SetDeadline(deadline); err != nil {
			return nil, err
		}
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	payload, err := json.Marshal(struct {
		*NativeSessionCall
		Value            any    `json:"value"`
		RoomID           int64  `json:"room_id,omitempty"`
		ProfileReference string `json:"profile_reference,omitempty"`
	}{NativeSessionCall: &in, Value: in.Value, RoomID: in.RoomID, ProfileReference: in.ProfileReference})
	if err != nil {
		return nil, err
	}
	if len(payload) > 8*1024*1024 {
		return nil, errors.New("native request exceeds 8 MiB")
	}
	if _, err := conn.Write(append(payload, '\n')); err != nil {
		return nil, err
	}
	reader := bufio.NewReader(io.LimitReader(conn, 8*1024*1024+1))
	line, err := reader.ReadBytes('\n')
	if err != nil {
		return nil, fmt.Errorf("reading native evo reply: %w; a timeout does not cancel an already started native operation", err)
	}
	if len(line) > 8*1024*1024 {
		return nil, errors.New("native reply exceeds 8 MiB")
	}
	var out map[string]any
	decoder := json.NewDecoder(strings.NewReader(string(line)))
	decoder.UseNumber()
	if err := decoder.Decode(&out); err != nil {
		return nil, fmt.Errorf("decoding original evo response: %w", err)
	}
	if out["ok"] != true {
		return nil, fmt.Errorf("original evo call failed (%v): %v", out["error_type"], out["error"])
	}
	out["execution_context"] = "running_evo_process"
	return out, nil
}
