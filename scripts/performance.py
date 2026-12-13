"""Run from the project root. Requirements: Python 3.10+, psutil, Go and Chrome."""
import argparse
import hashlib
import json
import math
import os
from pathlib import Path
import platform
import re
from statistics import median
import subprocess
import tempfile
import time

MODES = ['base', 'fetch', 'easylist', 'all']


def lists(folder, download):
    folder.mkdir(parents=True, exist_ok=True)
    source = Path('internal/subscriptions/manager.go').read_text(encoding='utf8')
    urls = dict(re.findall(r'"(\w+)":\s+"(https://[^"]+\.txt)"', source))
    if len(urls) != 5:
        raise ValueError('Expected five subscription URLs')
    hashes = {}
    for name, url in urls.items():
        path = folder / (name + '.txt')
        if download:
            subprocess.run(['curl', '-fsSL', '--proto', '=https', '--retry', '3',
                            '--max-time', '60', '-o', str(path), url], check=True)
        data = path.read_bytes()
        if not data.startswith(b'[Adblock') or not 10000 < len(data) <= 16 << 20:
            raise ValueError(name)
        hashes[name] = hashlib.sha256(data).hexdigest()
    return hashes


def block(binary, mode, folder):
    import psutil
    env = dict(os.environ, AB_MODE=mode, AB_LISTS=str(folder.resolve()))
    args = [binary, '-test.run=^TestPageTiming$', '-test.v', '-test.timeout=150s']
    result = {}
    with subprocess.Popen(args, env=env, stdout=subprocess.PIPE, text=True, encoding='utf8') as proc:
        monitor = psutil.Process(proc.pid)

        def sample():
            cpu = monitor.cpu_times()
            return time.monotonic(), cpu.user + cpu.system

        for line in proc.stdout:
            line = line.strip()
            if line in ('IDLE', 'ACTIVE'):
                now = sample()
                if line == 'ACTIVE':
                    result['idle_pct'] = 100 * (now[1]-start[1]) / (now[0]-start[0])
                start = now
            elif line.startswith('RESULT '):
                end = sample()
                result['active_pct'] = 100 * (end[1]-start[1]) / (end[0]-start[0])
                result['rss_mib'] = monitor.memory_info().rss / 2**20
                result.update(json.loads(line[7:]))
            else:
                print(line, flush=True)
        if proc.wait() or 'pages' not in result:
            raise RuntimeError(mode)
    return dict(result, mode=mode)


def report(blocks):
    for page in ['/', '/commercial']:
        for mode in MODES:
            runs = [r for r in blocks if r['mode'] == mode]
            times = sorted(x for r in runs for x in r['pages'][page])
            mid = median(times)
            if mode == 'base':
                base = mid
            p95 = times[math.ceil(.95*len(times))-1]
            print(f'{page} {mode} n={len(times)} median={mid:.2f} p95={p95:.2f} '
                  f'delta={mid-base:+.2f}ms {100*(mid/base-1):+.2f}%')


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--lists', type=Path, required=True)
    parser.add_argument('--download', action='store_true')
    parser.add_argument('--output', type=Path)
    args = parser.parse_args()
    digest = lists(args.lists, args.download)
    print(digest, flush=True)
    if not args.output:
        return
    blocks = []
    data = dict(system=platform.platform(), hashes=digest, blocks=blocks)
    with tempfile.TemporaryDirectory() as tmp:
        binary = str(Path(tmp) / 'browser.test.exe')
        subprocess.run(['go', 'test', '-c', '-tags', 'integration', '-o', binary,
                        './internal/browser'], check=True)
        for mode in MODES + MODES[::-1]:
            print(mode, flush=True)
            blocks.append(block(binary, mode, args.lists))
            args.output.write_text(json.dumps(data, indent=2)+'\n', encoding='utf8')
    report(blocks)


if __name__ == '__main__':
    main()
