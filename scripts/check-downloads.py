"""Verify exactly the six public assets against an independently pinned manifest."""
import hashlib
from pathlib import Path
import re
import subprocess


def verify(tag, folder, download):
    if not re.fullmatch(r'v\d+\.\d+\.\d+', tag):
        raise ValueError('invalid tag')
    base = 'AB-Chrome-' + tag
    expected = {base + suffix for suffix in (
        '-Windows-x64-Setup.exe', '-Windows-x64-Portable.zip',
        '-macOS-arm64.dmg', '-macOS-arm64.zip', '-source-with-deps.tar.gz')}
    expected.add(f'abchrome_{tag[1:]}_amd64.deb')
    pin = Path(__file__).resolve().parents[1] / 'docs' / 'checksums' / (tag + '.txt')

    def asset(name):
        path = folder / name
        if download:
            url = f'https://github.com/maoshultz-droid/ab-chrome-site/releases/download/{tag}/{name}'
            subprocess.run(['curl', '--proto', '=https', '-fsSL', '--retry', '3',
                            '--max-time', '180', '-o', str(path), url], check=True)
        return path

    if download:
        folder.mkdir(parents=True)
    lines = asset('SHA256SUMS').read_text('ascii').splitlines()
    if lines != pin.read_text('ascii').splitlines():
        raise ValueError('manifest differs from approved checksums')
    sums = {}
    for line in lines:
        digest, name = line.split('  ', 1)
        if not re.fullmatch('[a-f0-9]{64}', digest) or name in sums:
            raise ValueError('invalid checksum entry')
        sums[name] = digest
    if sums.keys() != expected:
        raise ValueError('unexpected package list')
    for name in sorted(expected):
        with asset(name).open('rb') as f:
            if hashlib.file_digest(f, 'sha256').hexdigest() != sums[name]:
                raise ValueError('checksum mismatch: ' + name)
        print('OK', name)


if __name__ == '__main__':
    import argparse
    parser = argparse.ArgumentParser()
    parser.add_argument('tag')
    parser.add_argument('folder', type=Path)
    parser.add_argument('--download', action='store_true')
    args = parser.parse_args()
    verify(args.tag, args.folder, args.download)
