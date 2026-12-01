#!/usr/bin/env python3
"""Start one block when the next five-hour window is unused:
wait_and_run.py <setup> <runs> <new directory> <window reset> <give up>

Times are ISO 8601 with an offset. It reads local Claude Code transcripts only,
so waiting spends no usage. Use on claude.ai or another device is not visible.
"""
import datetime as dt
import glob
import json
import os
import subprocess
import sys
import time

HERE = os.path.dirname(os.path.abspath(__file__))
PROJECTS = os.environ.get("UC_PROJECTS", os.path.expanduser("~/.claude/projects"))
RUN = os.environ.get("UC_RUN", os.path.join(HERE, "run.sh"))
POLL = float(os.environ.get("UC_POLL", "30"))
QUIET = float(os.environ.get("UC_QUIET", "600"))
WINDOW = 5 * 3600 + 120


def epoch(text):
    return dt.datetime.fromisoformat(text.replace("Z", "+00:00")).timestamp()


def clock(seconds):
    return time.strftime("%Y-%m-%d %H:%M:%S", time.localtime(seconds))


def log(message):
    print(f"{clock(time.time())} {message}", flush=True)


def activity(since, skip=None):
    """Model replies at or after `since`, as {transcript path: latest time}."""
    found = {}
    for path in glob.glob(os.path.join(PROJECTS, "**", "*.jsonl"), recursive=True):
        name = os.path.relpath(path, PROJECTS)
        if skip and skip in name.split(os.sep)[0]:
            continue
        try:
            if os.path.getmtime(path) < since:
                continue
            with open(path, errors="replace") as lines:
                for line in lines:
                    if '"assistant"' not in line:
                        continue
                    try:
                        event = json.loads(line)
                        if event.get("type") != "assistant":
                            continue
                        at = epoch(event["timestamp"])
                    except (ValueError, KeyError, TypeError, AttributeError):
                        continue
                    if at >= since and at > found.get(name, 0):
                        found[name] = at
        except OSError:
            continue
    return found


def main():
    if len(sys.argv) != 6:
        sys.exit(__doc__)
    setup, runs, directory, reset, give_up = sys.argv[1:]
    reset, give_up = epoch(reset), epoch(give_up)
    if os.path.exists(directory):
        sys.exit(f"{directory} already exists")
    log(f"waiting to run {setup} {runs} in {directory}; window resets {clock(reset)}; gives up {clock(give_up)}")
    said = None
    while True:
        now = time.time()
        if now >= give_up:
            log("gave up: no unused window before the deadline; no run started")
            return 1
        # Any reply since the reset has opened a window, so wait out a full one after it.
        used = activity(reset)
        earliest = max(reset + 60, max(used.values()) + WINDOW) if used else reset + 60
        recent = activity(now - QUIET)
        if now >= earliest and not recent:
            break
        names = sorted(recent or used)
        state = f"earliest start {clock(earliest)}; active: {', '.join(names) or 'none'}"
        if state != said:
            log(state)
            said = state
        time.sleep(POLL)
    started = time.time()
    log("starting the block")
    code = subprocess.call([RUN, setup, runs, directory])
    log(f"run.sh exit={code}")
    others = activity(started, skip="uc-block")
    if others:
        for name, at in sorted(others.items()):
            log(f"OTHER CLAUDE USE during the block: {name} last reply {clock(at)}")
    else:
        log("no other Claude use seen in local transcripts during the block")
    return code


if __name__ == "__main__":
    sys.exit(main())
