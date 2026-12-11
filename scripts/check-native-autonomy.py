#!/usr/bin/env python3
"""Qualify the native DIALux autonomy path on a disposable copy through MCP stdio."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import queue
import shutil
import subprocess
import sys
import threading
import time


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


class Mcp:
    def __init__(self, process):
        self.process = process
        self.responses = queue.Queue()
        self.request_id = 0
        self.reader = threading.Thread(target=self.read_stdout, daemon=True)
        self.reader.start()

    def read_stdout(self):
        try:
            for line in self.process.stdout:
                self.responses.put(json.loads(line))
        except (ValueError, OSError) as error:
            self.responses.put(error)
        finally:
            self.responses.put(None)

    def send(self, message):
        self.process.stdin.write(json.dumps({"jsonrpc": "2.0", **message}) + "\n")
        self.process.stdin.flush()

    def request(self, method, params, timeout=20):
        self.request_id += 1
        self.send({"id": self.request_id, "method": method, "params": params})
        deadline = time.monotonic() + timeout
        while True:
            try:
                answer = self.responses.get(timeout=max(0, deadline - time.monotonic()))
            except queue.Empty as error:
                raise RuntimeError(f"MCP timed out during {method}.") from error
            if isinstance(answer, Exception):
                raise RuntimeError("Could not decode MCP stdout.") from answer
            require(isinstance(answer, dict) and answer.get("jsonrpc") == "2.0",
                    "The MCP server ended or returned an invalid JSON-RPC response.")
            if "id" not in answer and "method" in answer:
                continue
            require(answer.get("id") == self.request_id, f"Unexpected response ID for {method}.")
            require("error" not in answer, f"{method}: {answer.get('error')}")
            require(isinstance(answer.get("result"), dict), f"Missing result for {method}.")
            return answer["result"]

    def call(self, name, arguments, timeout=30, allow_error=False):
        result = self.request("tools/call", {"name": name, "arguments": arguments}, timeout)
        if allow_error:
            return result
        return structured(name, result)

    def tool_list(self):
        tools = {}
        cursor = None
        seen_cursors = set()
        for _ in range(100):
            page = self.request("tools/list", {"cursor": cursor} if cursor else {})
            for tool in page["tools"]:
                name = tool["name"]
                require(name not in tools, f"Repeated MCP tool name: {name}")
                tools[name] = tool
            cursor = page.get("nextCursor")
            if not cursor:
                return tools
            require(cursor not in seen_cursors, "Repeated MCP tools/list cursor.")
            seen_cursors.add(cursor)
        raise RuntimeError("MCP tools/list exceeded the 100-page smoke limit.")


def structured(name, result):
    require(not result.get("isError"), f"{name}: {result.get('content')}")
    value = result.get("structuredContent")
    require(isinstance(value, dict), f"{name} did not return structured evidence.")
    return value


def sha256(path):
    digest = hashlib.sha256()
    with path.open("rb") as file:
        for block in iter(lambda: file.read(1024 * 1024), b""):
            digest.update(block)
    return digest.hexdigest()


def check_room_profile(mcp, pid, room_id, fixture_count):
    request = {"pid": pid, "room_id": room_id, "profile_reference": "34.5.1"}
    for invalid in ({**request, "profile_reference": "34.999"}, {**request, "room_id": 9223372036854775807}):
        reply = mcp.call("dialux_set_room_profile", invalid, allow_error=True)
        require(reply.get("isError") is True, "The profile operation accepted an invalid request.")

    changed = mcp.call("dialux_set_room_profile", request)
    result = changed["result"]
    profile, workplane = result["applied_profile"], result["workplane"]
    require(changed["pid"] == pid and result["room"]["id"] == room_id and result["status"] == "updated"
            and result["previous_profile"]["reference"] != profile["reference"]
            and result["project_saved"] is False, "The profile operation did not update just the expected room.")
    require(profile["reference"] == "34.5.1" and 0 < profile["effective_maintained_illuminance_lx"]
            and 0 < profile["minimum_uniformity_u0"] <= 1 and workplane["id"] > 0,
            "The installed meeting-room catalog or working-plane readback was incomplete.")
    require(result["calculation"]["requires_recalculation_before_verification"] is True,
            "A profile change must request fresh calculation evidence.")

    unchanged = mcp.call("dialux_set_room_profile", request)["result"]
    require(unchanged["status"] == "unchanged" and unchanged["applied_profile"] == profile
            and unchanged["workplane"] == workplane, "Reapplying the same profile was not idempotent.")
    snapshot = mcp.call("dialux_project_snapshot", {"pid": pid, "limit": 1})["result"]
    require(snapshot["totals"]["luminaires"] == fixture_count, "The luminaire count changed when assigning a profile.")
    calculation_mgr = "IInteractionResultsHandlingModule.SceneCalculationMgr"
    mcp.call("dialux_session_call", {"pid": pid, "operation": "invoke", "path": calculation_mgr + ".StartCalculation",
                                   "arguments": [False, "GenerateTexturesCurrent", False, False]})
    deadline = time.monotonic() + 150
    while time.monotonic() < deadline:
        state = mcp.call("dialux_session_call", {"pid": pid, "operation": "get", "path": calculation_mgr})["result"]["snapshot"]
        if (state["IsCalculating"] is False and state["ActiveCalculationTypeHasResults"] is True
                and state["CanStartContinueCalculation"] is False):
            return result
        time.sleep(1)
    raise RuntimeError("The original DIALux recalculation did not finish with results.")


def matches_file(observed, expected):
    return isinstance(observed, str) and os.path.normcase(os.path.abspath(observed)) == os.path.normcase(
        os.path.abspath(expected)
    )


def close_test_evo(process, pid, archive):
    # Verify both ownership by this exact MCP process and the unique fixture path before stopping a process.
    # A failed startup may leave a child even when session_start did not return its PID.
    script = """
$ErrorActionPreference = 'Stop'
$parentId = [int]$env:DIALUX_SMOKE_PARENT
$expectedId = [int]$env:DIALUX_SMOKE_CHILD
$archive = $env:DIALUX_SMOKE_ARCHIVE
$children = @(Get-CimInstance Win32_Process -Filter "ParentProcessId=$parentId AND Name='DIALux_x64.exe'")
foreach ($child in $children) {
    if ($expectedId -and $child.ProcessId -ne $expectedId) { continue }
    if (-not $child.CommandLine -or
        $child.CommandLine.IndexOf($archive, [StringComparison]::OrdinalIgnoreCase) -lt 0) {
        throw "Could not confirm the smoke fixture for DIALux process $($child.ProcessId). It was left running."
    }
    Stop-Process -Id $child.ProcessId -Force -ErrorAction Stop
}
"""
    env = {
        **os.environ,
        "DIALUX_SMOKE_PARENT": str(process.pid),
        "DIALUX_SMOKE_CHILD": str(pid or 0),
        "DIALUX_SMOKE_ARCHIVE": str(archive),
    }
    run = subprocess.run(
        ["powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script],
        env=env,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        timeout=15,
    )
    require(run.returncode == 0, f"Could not clean up the isolated DIALux test: {run.stderr!r}")


def check_page_inventory(mcp, pid, archive, args):
    rooms, fixtures = [], []
    offset = 0
    expected = None
    for _ in range(200):
        reply = mcp.call("dialux_project_snapshot", {
            "pid": pid, "offset": offset, "limit": args.page_size, "timeout_seconds": 15
        })
        require(reply.get("pid") == pid, "Snapshot returned a different process.")
        page = reply["result"]
        project, calculation, totals = page["project"], page["calculation"], page["totals"]
        require(
            page["build"] == args.expect_build and page["project_loaded"] is True
            and matches_file(project["path"], archive),
            "Snapshot did not open the requested scratch project on the expected native build.",
        )
        state = (project, calculation, totals)
        if expected is None:
            expected = state
        require(state == expected, "The project or calculation state changed while paging.")
        require(page["offset"] == offset and page["limit"] == args.page_size, "Paging mismatch.")
        require(
            len(page["rooms"]) == min(args.page_size, max(0, totals["rooms"] - offset))
            and len(page["luminaires"]) == min(args.page_size, max(0, totals["luminaires"] - offset)),
            "Row counts do not match the requested page and project totals.",
        )
        rooms.extend(page["rooms"])
        fixtures.extend(page["luminaires"])
        next_offset = page["next_offset"]
        if next_offset is None:
            break
        require(next_offset == offset + args.page_size, "Unexpected next_offset.")
        offset = next_offset
    else:
        raise RuntimeError("The fixture exceeded the 200-page smoke limit.")

    project, calculation, totals = expected
    require(
        calculation["is_calculating"] is False and calculation["active_calculation_type_has_results"] is True
        and calculation["active_light_scene_id"] is not None,
        "The fixture must have available active-scene results with no calculation in progress.",
    )
    require(rooms and fixtures and len(rooms) == totals["rooms"] and len(fixtures) == totals["luminaires"],
            "Expected a calculated fixture with room and luminaire inventory.")
    for records in (rooms, fixtures):
        ids = [record["id"] for record in records]
        require(ids == sorted(set(ids)), "Expected unique records sorted by native object ID.")
    require(any(room.get("has_workplane") is True for room in rooms), "No modeled workplane was discovered.")
    if args.expect_room:
        require(set(args.expect_room).issubset(room["name"] for room in rooms), "An expected room is missing.")
    if args.expect_fixture_count is not None:
        require(len(fixtures) == args.expect_fixture_count, "The luminaire count does not match the fixture.")
    empty_reply = mcp.call("dialux_project_snapshot", {"pid": pid, "offset": max(len(rooms), len(fixtures)), "limit": 1})
    empty = empty_reply["result"]
    require(not empty["rooms"] and not empty["luminaires"] and empty["next_offset"] is None and empty["totals"] == totals,
            "An offset at the end must return empty inventories with stable totals.")
    return project, calculation, totals, rooms, fixtures


def check_existing_session_calls(mcp, pid, archive, project):
    status = mcp.call("dialux_session_call", {"pid": pid, "operation": "status"})["result"]
    require(status["project_ready"] is True and matches_file(status["project_path"], archive),
            "The established status action did not report the exact scratch project as ready.")
    result = mcp.call("dialux_session_call", {
        "pid": pid, "operation": "get", "path": "project_manager.Project"
    })["result"]
    require(result["snapshot"]["ObjectName"] == project["name"] and result["snapshot"]["ObjectId"] == project["id"],
            "The established get call disagrees with the snapshot's project identity.")


def check_pdf(mcp, pid, pdf, required_workplane_id=None):
    request = {"pid": pid, "operation": "export_report", "output_path": str(pdf), "timeout_seconds": 115}
    reply = mcp.call("dialux_session_call", request, timeout=125, allow_error=True)
    if reply.get("isError") and "still collecting manufacturer data" in str(reply.get("content")):
        require(not pdf.exists(), "The first export returned a readiness error but wrote the destination.")
        time.sleep(2)
        reply = mcp.call("dialux_session_call", request, timeout=125, allow_error=True)
    report = structured("dialux_session_call export_report", reply)["result"]
    require(
        matches_file(report["output_path"], pdf) and report["page_count"] > 0 and report["bytes"] == pdf.stat().st_size,
        "Native PDF metadata does not match the requested export.",
    )
    with pdf.open("rb") as file:
        require(file.read(5) == b"%PDF-", "Native export did not produce a PDF header.")
    if required_workplane_id is not None:
        require(any(page["calculation_element_id"] == required_workplane_id for page in report["selected_pages"]),
                "Native export omitted the updated workplane.")
    return {"page_count": report["page_count"], "bytes": report["bytes"], "sha256": sha256(pdf)}


def run_smoke(args):
    require(sys.platform == "win32", "The native DIALux smoke requires Windows.")
    repo = Path(__file__).resolve().parents[1]
    fixture = args.fixture.resolve(strict=True)
    project_root = (args.project_root or repo).resolve(strict=True)
    server = (args.server or project_root / "bin" / "dialux-mcp.exe").resolve(strict=True)
    output = args.output_dir.resolve()
    require(fixture.is_file() and fixture.suffix.lower() == ".evo", "Provide an existing calculated .evo fixture.")
    output.mkdir(parents=True, exist_ok=False)
    archive = output / "working-copy.evo"
    shutil.copyfile(fixture, archive)
    source_sha = sha256(fixture)
    require(sha256(archive) == source_sha, "Scratch fixture does not match the source.")
    command = [str(server), "--project-root", str(project_root)]
    if args.dialux_path:
        command += ["--dialux-path", str(args.dialux_path.resolve(strict=True))]
    report = None
    isolated = False
    room_profile = None
    with (output / "mcp-stderr.log").open("xb") as log:
        process = subprocess.Popen(command, cwd=project_root, stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                                   stderr=log, encoding="utf-8", text=True)
        mcp = Mcp(process)
        pid = None
        try:
            initialization = mcp.request("initialize", {
                "protocolVersion": "2025-03-26", "capabilities": {},
                "clientInfo": {"name": "native-autonomy-smoke", "version": "1"},
            })
            require(initialization["serverInfo"]["name"] == "dialux-mcp", "Unexpected MCP server identity.")
            mcp.send({"method": "notifications/initialized"})
            tools = mcp.tool_list()
            require(tools.get("dialux_project_snapshot", {}).get("annotations", {}).get("readOnlyHint") is True,
                    "The installed MCP did not advertise the read-only project snapshot.")
            bad = mcp.call("dialux_project_snapshot", {"pid": 1, "limit": 0}, allow_error=True)
            require(bad.get("isError") and "limit must be from 1 to 200" in str(bad.get("content")),
                    "The project snapshot must reject an invalid limit before contacting a process.")
            session = mcp.call("dialux_session_start", {
                "path": str(archive), "startup_timeout_seconds": args.startup_timeout,
            }, timeout=args.startup_timeout + 15)
            pid = session["pid"]
            require(pid > 0 and session["project_loaded"] is True and matches_file(session["source_project"], archive),
                    "Startup did not confirm the requested scratch project.")
            project, calculation, totals, rooms, fixtures = check_page_inventory(mcp, pid, archive, args)
            check_existing_session_calls(mcp, pid, archive, project)
            if args.show_room_results:
                room = next(room for room in rooms if room.get("has_workplane"))
                command = {"pid": pid, "room_id": room["id"]}
                missing = mcp.call("dialux_show_room_results",
                                   {**command, "room_id": 9223372036854775807}, allow_error=True)
                require(missing.get("isError") is True, "Unknown room unexpectedly accepted.")
                for _ in range(2):
                    displayed = mcp.call("dialux_show_room_results", command)["result"]
                    require(displayed["room_id"] == room["id"] and displayed["workplane_id"] > 0
                            and displayed["panel_visible"] and displayed["row_expanded"]
                            and displayed["light_scene_id"] == calculation["active_light_scene_id"]
                            and displayed["average_lx"] >= 0 and 0 <= displayed["uniformity_u0"] <= 1,
                            "Native workplane display verification failed.")
            if args.check_isolated_read:
                native = mcp.call("dialux_read_native", {"path": str(archive)}, timeout=110)
                require({(r["id"], r["name"]) for r in native["rooms"]} == {(r["id"], r["name"]) for r in rooms}
                        and {r["id"] for r in native["luminaires"]} == {r["id"] for r in fixtures},
                        "The isolated archive reader and live snapshot disagree.")
                isolated = True
            if args.check_room_profile:
                require(len(rooms) == 1 and rooms[0].get("has_workplane") is True,
                        "Room profile qualification requires a single-room fixture with a workplane.")
                room_profile = check_room_profile(mcp, pid, rooms[0]["id"], len(fixtures))
            if args.export_pdf:
                workplane_id = room_profile["workplane"]["id"] if room_profile else None
                report = check_pdf(mcp, pid, output / "native-report.pdf", workplane_id)
        finally:
            try:
                close_test_evo(process, pid, archive)
            finally:
                process.stdin.close()
                try:
                    process.wait(timeout=10)
                except subprocess.TimeoutExpired:
                    process.kill()
                    process.wait(timeout=5)
                mcp.reader.join(timeout=2)
                process.stdout.close()
    require(sha256(fixture) == sha256(archive) == source_sha, "The source or scratch archive changed.")
    evidence = {
        "status": "pass", "build": args.expect_build, "fixture_sha256": source_sha,
        "project_name": project["name"], "totals": totals, "calculation_state": calculation,
        "existing_session_calls": True, "isolated_archive_readback": isolated, "native_pdf": report,
        "room_profile": room_profile,
    }
    with (output / "evidence.json").open("x", encoding="utf-8") as file:
        json.dump(evidence, file, indent=2, ensure_ascii=False)
        file.write("\n")
    print(json.dumps(evidence, ensure_ascii=True))


def bounded(low, high):
    def parse(value):
        number = int(value)
        if number < low or number > high:
            raise argparse.ArgumentTypeError(f"expected an integer between {low} and {high}")
        return number
    return parse


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--fixture", required=True, type=Path, help="Existing calculated EVO fixture.")
    parser.add_argument("--output-dir", required=True, type=Path, help="New directory for scratch files and evidence.")
    parser.add_argument("--server", type=Path, help="MCP executable. Defaults to bin/dialux-mcp.exe under the project root.")
    parser.add_argument("--project-root", type=Path, help="Root containing the built native helpers. Defaults to this repository.")
    parser.add_argument("--dialux-path", type=Path, help="DIALux.exe for a non-default installation.")
    parser.add_argument("--startup-timeout", type=bounded(1, 240), default=150, help="Native startup deadline in seconds.")
    parser.add_argument("--page-size", type=bounded(1, 200), default=1, help="Rows per inventory; 1 exercises pagination.")
    parser.add_argument("--expect-build", default="5.14.1.2", help="Expected build reported by the snapshot.")
    parser.add_argument("--expect-room", action="append", help="Expected room name. Can be provided more than once.")
    parser.add_argument("--expect-fixture-count", type=bounded(1, 40000), help="Expected number of luminaires.")
    parser.add_argument("--check-isolated-read", action="store_true", help="Also compare the isolated archive reader against the live inventory.")
    parser.add_argument("--show-room-results", action="store_true", help="Verify expanded native workplane results on a calculated fixture.")
    parser.add_argument("--check-room-profile", action="store_true",
                        help="Use a one-room calculated fixture on the European 2021 template with a profile other than 34.5.1.")
    parser.add_argument("--export-pdf", action="store_true", help="Also export and inspect basic integrity of a native PDF.")
    options = parser.parse_args()
    try:
        run_smoke(options)
    except (RuntimeError, OSError, KeyError, subprocess.SubprocessError) as exc:
        parser.exit(1, f"Native autonomy smoke failed: {exc}\n")
