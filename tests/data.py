"""Populate a disposable exFAT image without mounts or elevated privileges."""
from pathlib import Path
import sys

from FATtools import Volume

assert Path('data.img').is_file()
volume = Volume.vopen('data.img', 'r+b')
folder = volume.opendir('isos') or volume.mkdir('isos')
for name in folder.listdir():
    folder.erase(name)
for source in map(Path, sys.argv[1:]):
    target = folder
    for directory in source.parent.parts:
        target = target.opendir(directory) or target.mkdir(directory)
    Volume.copy_in([str(source)], target)
volume.flush()
