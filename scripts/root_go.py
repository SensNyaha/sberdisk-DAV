#!/usr/bin/env python3
"""Run the root Go module's checks without traversing private dist artifacts."""
import argparse
from pathlib import Path
import subprocess

ROOT = Path(__file__).resolve().parents[1]
PACKAGES = ("./cmd/...", "./internal/...", "./pkg/...")
ACTIONS = ("list", "test", "vet")


def run(action, flags=(), *, root=ROOT):
    if action not in ACTIONS:
        raise ValueError("unsupported Go action")
    # Explicit roots, not ./...: ignored dist directories can contain sealed
    # source copies, private evidence and platform-specific test helpers.
    # Nested integration modules have their own independent release gates.
    return subprocess.run(
        ["go", action, *flags, *PACKAGES], cwd=root, check=False
    ).returncode


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=ACTIONS)
    args, flags = parser.parse_known_args()
    return run(args.action, flags)


if __name__ == "__main__":
    raise SystemExit(main())
