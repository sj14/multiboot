"""Select CI checks from the complete push or pull request diff."""
import os
from pathlib import Path
import subprocess


PLATFORMS = {"linux", "windows", "macos"}
ALL = PLATFORMS | {"grub", "package"}


def checks_for(path):
    if path in {"README.md", "LICENSE"} or path.startswith("portable/"):
        return {"package"}
    if path in {"COMPATIBILITY.md", "DEVELOPMENT.md", ".gitignore", "renovate.json"}:
        return set()
    if path.startswith("releases/") and path.endswith(".md"):
        return set()
    if path == "tests/installer.nix":
        return {"linux", "package"}
    if path in {"tests/windows.ps1", "tests/windows-install.ps1", "installer/internal/disk/storage.ps1"}:
        return {"windows"}
    if path == "tests/macos-install.sh":
        return {"macos"}
    if path in {"tests/data.py", "tests/extents.py", "tests/image.sh"}:
        return {"grub"}
    if path == "tests/installed.py":
        return PLATFORMS
    if path.startswith("installer/"):
        if path == "installer/internal/disk/list.go":
            return {"windows", "macos"}
        name = Path(path).stem.removesuffix("_test")
        if name.endswith("_windows"):
            return {"windows"}
        if name.endswith("_darwin"):
            return {"macos"}
        if name.endswith("_linux"):
            return {"linux", "package"}
        if name.endswith("_unix"):
            return {"linux", "macos", "package"}
        return PLATFORMS | {"package"}
    # Firmware, shared boot helpers, CI itself and unknown inputs are global.
    return ALL


def selected_checks():
    if os.environ["GITHUB_REF_TYPE"] == "tag" or os.environ["GITHUB_EVENT_NAME"] == "release":
        return ALL
    if os.environ["GITHUB_EVENT_NAME"] == "pull_request":
        revision = f"{os.environ['PR_BASE']}...{os.environ['PR_HEAD']}"
    else:
        before = os.environ["BEFORE"]
        if not before:
            return ALL
        if before == "0" * 40:
            branch = os.environ["DEFAULT_BRANCH"]
            if os.environ["GITHUB_REF_NAME"] == branch:
                return ALL
            revision = f"refs/remotes/origin/{branch}...HEAD"
        else:
            revision = f"{before}..HEAD"
    # Treat a rename as a deletion and an addition, including across platforms.
    diff = subprocess.run(["git", "diff", "--no-renames", "--name-only", "-z", revision, "--"],
                          stdout=subprocess.PIPE)
    if diff.returncode:
        print("No reliable comparison available; running all checks")
        return ALL
    checks = set()
    for path in diff.stdout.split(b"\0"):
        if path:
            checks.update(checks_for(os.fsdecode(path)))
    return checks


if __name__ == "__main__":
    selected = selected_checks()
    print("Selected checks:", ", ".join(sorted(selected)) or "none")
    with open(os.environ["GITHUB_OUTPUT"], "a") as output:
        for check in sorted(ALL):
            print(f"{check}={str(check in selected).lower()}", file=output)
