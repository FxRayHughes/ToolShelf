"""Native or cross builds. Run from any directory with Python 3.9+."""
import argparse
import os
from pathlib import Path
import plistlib
import re
import shutil
import struct
import subprocess
import zipfile

ROOT = Path(__file__).resolve().parent
os.chdir(ROOT)
BIN = ROOT / 'bin'
VERSION = re.search(r'^  version: "(\d+\.\d+\.\d+)"', Path('build/config.yml').read_text(encoding='utf8'), re.M)[1]
PLATFORMS = ('darwin', 'linux', 'windows')
ARCHES = ('amd64', 'arm64')
MARKERS = {'windows': ['WinGet', 'Chocolatey', 'Scoop'], 'darwin': ['MacPorts', 'App Store'],
           'linux': ['Flatpak', 'Zypper', 'Pacman']}


def run(*args, env=None):
    subprocess.run(args, env=env, check=True)


def verify_ui(target):
    bundle = '\n'.join(p.read_text(encoding='utf-8') for p in Path('frontend/dist/assets').glob('*.js'))
    for system, markers in MARKERS.items():
        for text in markers:
            if (text in bundle) != (system == target):
                raise RuntimeError(f'{target}: unexpected source inclusion/exclusion: {text}')
    if ('Homebrew' in bundle) != (target != 'windows'):
        raise RuntimeError('Homebrew target mismatch')


def package(target, arch, exe):
    # Store POSIX permissions even when the host filesystem is Windows.
    archive = BIN / f'ToolShelf-{target}-{arch}.zip'
    with zipfile.ZipFile(archive, 'w') as z:
        def add(name, content, mode=0o644):
            entry = zipfile.ZipInfo(name)
            entry.create_system = 3
            entry.external_attr = (0o100000 | mode) << 16
            z.writestr(entry, content, compress_type=zipfile.ZIP_DEFLATED)
        if target == 'darwin':
            base = 'ToolShelf.app/Contents/'
            info = dict(CFBundleName='ToolShelf', CFBundleExecutable='ToolShelf', CFBundlePackageType='APPL',
                        CFBundleIdentifier='local.toolshelf.desktop', CFBundleIconFile='ToolShelf.icns',
                        CFBundleShortVersionString=VERSION, CFBundleVersion=VERSION, NSHighResolutionCapable=True)
            add(base + 'Info.plist', plistlib.dumps(info))
            png = Path('frontend/public/toolshelf.png').read_bytes()
            add(base + 'Resources/ToolShelf.icns', struct.pack('>4sI4sI', b'icns', len(png)+16, b'ic09', len(png)+8) + png)
            add(base + 'MacOS/ToolShelf', exe.read_bytes(), 0o755)
        else:
            add(exe.name, exe.read_bytes(), 0o755)
    print(archive, flush=True)


def build(target, arch):
    out = BIN / f'{target}-{arch}'
    out.mkdir(exist_ok=True, parents=True)
    tags = 'production,purego'
    flags = f'-s -w -X foundation/internal/shelf.appVersion=v{VERSION}'
    exe = out / 'ToolShelf'
    if target == 'windows':
        tags = 'production'
        flags += ' -H windowsgui'
        exe = exe.with_suffix('.exe')
        run('wails3', 'generate', 'syso', '-arch', arch, '-icon', 'build/windows/toolshelf.ico',
            '-info', 'build/windows/info.json', '-manifest', 'build/windows/wails.exe.manifest',
            '-out', f'toolshelf_windows_{arch}.syso')
    env = dict(os.environ, GOOS=target, GOARCH=arch, CGO_ENABLED='0')
    run('go', 'build', '-trimpath', '-tags', tags, '-ldflags', flags, '-o', exe, '.', env=env)
    package(target, arch, exe)
    if target == 'windows' and arch == 'amd64' and not os.getenv('TOOLSHELF_SKIP_LOCAL_COPY'):
        try:
            shutil.copyfile(exe, BIN / exe.name)
        except PermissionError:
            print('ToolShelf.exe is running. New version available in', out)


if __name__ == '__main__':
    host, cpu = subprocess.check_output(['go', 'env', 'GOHOSTOS', 'GOHOSTARCH'], text=True).split()
    parser = argparse.ArgumentParser()
    parser.add_argument('--target', choices=(*PLATFORMS, 'all'), default=host)
    parser.add_argument('--arch', choices=(*ARCHES, 'all'), default=cpu)
    args = parser.parse_args()
    pnpm = shutil.which('pnpm')
    if not pnpm:
        parser.error('pnpm not found')
    run(pnpm, '--dir', 'frontend', 'install', '--frozen-lockfile')
    run('go', 'test', './internal/shelf')
    targets = [t for t in PLATFORMS if t != host] + [host] if args.target == 'all' else [args.target]
    for target in targets:
        print('Frontend:', target, flush=True)
        run(pnpm, '--dir', 'frontend', 'run', 'build', env=dict(os.environ, TOOLSHELF_TARGET=target))
        verify_ui(target)
        for arch in ARCHES if args.arch == 'all' else [args.arch]:
            build(target, arch)
