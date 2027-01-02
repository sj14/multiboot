"""Build a Rock Ridge skeleton. GRUB appends the selected ISO's own binaries."""
from datetime import datetime, timezone
import os
from pathlib import Path
import struct
import subprocess

files = [
    "bin/kenv", "bin/sh", "bin/sleep",
    "sbin/gconcat", "sbin/gnop", "sbin/init", "sbin/reboot",
    "libexec/ld-elf.so.1", "lib/geom/geom_concat.so", "lib/geom/geom_nop.so",
    "lib/libbsdxml.so.4", "lib/libc.so.7", "lib/libcrypt.so.5", "lib/libedit.so.8",
    "lib/libgeom.so.5", "lib/libmd.so.7", "lib/libsbuf.so.6", "lib/libsys.so.7",
    "lib/libtinfow.so.9", "lib/libutil.so.10", "lib/libxo.so.0",
]

root = Path("root")
for directory in ["dev", "etc", "var/run", "reroot", "lib/geom", "libexec", "bin", "sbin"]:
    (root / directory).mkdir(parents=True, exist_ok=True)
(root / "etc/rc").write_bytes(Path(__file__).with_name("rc").read_bytes())
for name in files + ["etc/map"]:
    (root / name).touch(mode=0o755)
# xorriso needs an explicit date for the Rock Ridge file timestamps.
epoch = int(os.environ.get("SOURCE_DATE_EPOCH", "0"))
iso_date = datetime.fromtimestamp(epoch, timezone.utc).strftime("%Y%m%d%H%M%S00")
subprocess.run(["xorriso", "-as", "mkisofs", "-quiet", "-r", "-V", "DTROOT",
                f"--modification-date={iso_date}", "--set_all_file_dates", iso_date,
                "-no-pad", "-o", "root.iso", str(root)], check=True)
image = Path("root.iso").read_bytes()


def record(path):
    """Locate a placeholder by its Rock Ridge NM entry within each directory."""
    entry = 16 * 2048 + 156
    for component in path.split("/"):
        start, _, size = struct.unpack_from("<III", image, entry + 2)
        name = component.encode()
        nm = b"NM" + bytes([5 + len(name), 1, 0]) + name
        pos = start * 2048
        end = pos + size
        while pos < end:
            length = image[pos]
            if not length:
                pos += 2048 - pos % 2048
                continue
            if nm in image[pos:pos + length]:
                entry = pos
                break
            pos += length
        else:
            raise ValueError(path)
    return entry


print("static const unsigned char root_template[] = {")
for offset in range(0, len(image), 32):
    print(",".join(map(str, image[offset:offset + 32])) + ",")
print("};")
print(f"enum {{ map_record = {record('etc/map')} }};")
print("static const struct { const char *path; unsigned pos; } root_files[] = {")
for name in files:
    print(f'  {{ "(loop)/{name}", {record(name)} }},')
print("};")
