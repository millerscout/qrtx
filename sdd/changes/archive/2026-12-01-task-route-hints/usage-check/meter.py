"""Check a block's five-hour window from its run streams: meter.py <block directory>.

Exit 0: the block is in one fresh window so far. Exit 1: it is void.
"""
import glob
import json
import os
import sys

FRESH = 0.02


def run_number(path):
    return int(os.path.basename(os.path.dirname(path)).split("-")[1])


reports = []
for path in sorted(glob.glob(os.path.join(sys.argv[1], "run-*", "stream.jsonl")), key=run_number):
    for line in open(path, errors="replace"):
        try:
            event = json.loads(line)
            window = event["rate_limit_info"]["unifiedWindows"]["five_hour"]
            reports.append((float(window["utilization"]), window["resetsAt"]))
        except (ValueError, KeyError, TypeError):
            continue

if not reports:
    print("meter void: no utilization reported")
    sys.exit(1)
first, last = reports[0][0], reports[-1][0]
resets = sorted({reset for _, reset in reports})
line = f"first={first * 100:.0f}% last={last * 100:.0f}% points={last * 100:.0f} resets={resets}"
if first > FRESH:
    print(f"meter void: window not fresh, {line}")
    sys.exit(1)
if len(resets) > 1:
    print(f"meter void: window reset during the block, {line}")
    sys.exit(1)
print(f"meter ok: {line}")
