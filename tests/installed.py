"""Verify and USB-boot the updated disk from any native installer test."""
import argparse
from contextlib import chdir
import json
import os
from pathlib import Path
import subprocess
import tempfile

from check import boot, empty_menu


PARTITION_TYPES = [
    "21686148-6449-6E6F-744E-656564454649",  # BIOS boot
    "C12A7328-F81F-11D2-BA4B-00A0C93EC93B",  # EFI system
    "EBD0A0A2-B9E5-4433-87C0-68B6B72699C7",  # Microsoft basic data
]


def partitions(image):
    # sfdisk can fall back to the backup GPT and still exit successfully.
    # Reject warnings as well as an outright failure on these fresh disks.
    result = subprocess.run(["sfdisk", "--json", image], check=True,
                            capture_output=True, text=True)
    if result.stderr:
        raise RuntimeError(result.stderr)
    table = json.loads(result.stdout)["partitiontable"]
    parts = table["partitions"]
    if (table["label"] != "gpt" or table["unit"] != "sectors" or
            table["sectorsize"] != 512 or [p["type"] for p in parts] != PARTITION_TYPES):
        raise ValueError("expected a 512-byte-sector GPT with BIOS, EFI and data partitions")
    subprocess.run(["sfdisk", "--verify", image], check=True)
    return parts


def check_volume(image, part, checker, work):
    # Use a bounded copy so fsck needs neither root nor a loop device.
    volume = work / "partition.img"
    subprocess.run(["dd", f"if={image}", f"of={volume}", "bs=1M", "conv=sparse",
                    f"skip={part['start'] * 512}B", f"count={part['size'] * 512}B",
                    "status=none"], check=True)
    if volume.stat().st_size != part["size"] * 512:
        raise ValueError("truncated partition")
    subprocess.run([checker, "-n", volume], check=True)
    volume.unlink()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("image", type=Path)
    parser.add_argument("--expect-iso")
    args = parser.parse_args()
    image = args.image.resolve(strict=True)
    if not image.is_file():
        parser.error("expected a regular raw disk image")
    _, esp, data = partitions(image)
    with tempfile.TemporaryDirectory() as directory:
        work = Path(directory)
        check_volume(image, esp, "fsck.fat", work)
        check_volume(image, data, "fsck.exfat", work)
        (work / "usb.img").symlink_to(image)
        marker = f"Found /isos/{args.expect_iso}" if args.expect_iso else empty_menu
        with chdir(work):
            for firmware in ("bios", "uefi", "ia32", "arm64"):
                os.environ["FIRMWARE"] = firmware
                boot(args.expect_iso, marker, usb=True)


if __name__ == "__main__":
    main()
