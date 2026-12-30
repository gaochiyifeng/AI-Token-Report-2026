"""Cross-build the universal macOS client. Signing is a separate release step."""
import argparse
import os
from pathlib import Path
import plistlib
import struct
import subprocess
import tempfile
import zipfile

ROOT = Path(__file__).resolve().parent
ARCH = {'amd64': 0x01000007, 'arm64': 0x0100000c}
ICON = 'starletter.icns'
VERSION = '2.2.0'


def universal(go, work):
    result = bytearray(struct.pack('>II', 0xcafebabe, len(ARCH)) + bytes(20 * len(ARCH)))
    for i, (arch, expected) in enumerate(ARCH.items()):
        dest = work / arch
        env = dict(os.environ, GOOS='darwin', GOARCH=arch, CGO_ENABLED='0')
        subprocess.run([go, 'build', '-trimpath', '-buildvcs=false',
                        '-ldflags', '-s -w', '-o', str(dest),
                        './cmd/collector'], cwd=ROOT, env=env, check=True)
        data = dest.read_bytes()
        magic, cpu, sub, kind = struct.unpack_from('<IIII', data)
        if (magic, cpu, kind) != (0xfeedfacf, expected, 2):
            raise ValueError(f'Invalid Mach-O {arch}')
        # Each complete executable, including any linker signature, is
        # copied verbatim. Slice offsets have 16 KiB alignment.
        result.extend(bytes(-len(result) % 16384))
        struct.pack_into('>IIIII', result, 8 + i * 20, cpu, sub, len(result), len(data), 14)
        result.extend(data)
    return result


def bundle(go, work):
    name = 'AI-Token-Report'
    prefix = name + '.app/Contents/'
    icon = (ROOT / 'branding' / ICON).read_bytes()
    if len(icon) <= 16 or struct.unpack_from('>4sI', icon) != (b'icns', len(icon)):
        raise ValueError('Invalid macOS icon container')
    metadata = {
        'CFBundleDisplayName': 'AI Token Report',
        'CFBundleExecutable': 'AI-Token-Report',
        'CFBundleName': name,
        'CFBundlePackageType': 'APPL',
        'CFBundleIdentifier': 'xyz.ccapis.starletter2026',
        'CFBundleIconFile': ICON,
        'CFBundleShortVersionString': VERSION,
        'CFBundleVersion': '9',
        'CFBundleInfoDictionaryVersion': '6.0',
        'LSUIElement': True,
    }
    target = ROOT / 'dist' / (name + '-macOS.zip')
    contents = universal(go, work)
    with zipfile.ZipFile(target, 'w') as archive:
        for path, permission, data in [
            ('Info.plist', 0o100644, plistlib.dumps(metadata)),
            ('MacOS/AI-Token-Report', 0o100755, contents),
            ('Resources/' + ICON, 0o100644, icon),
        ]:
            f = zipfile.ZipInfo(prefix + path, (2026, 12, 30, 0, 0, 0))
            f.create_system = 3
            f.external_attr = permission << 16
            archive.writestr(f, data, compress_type=zipfile.ZIP_DEFLATED, compresslevel=7)
    with zipfile.ZipFile(target) as archive:
        meta = plistlib.loads(archive.read(prefix + 'Info.plist'))
        entry = archive.getinfo(prefix + 'MacOS/' + meta['CFBundleExecutable'])
        resource = archive.getinfo(prefix + 'Resources/' + meta['CFBundleIconFile'])
        if (meta != metadata or (entry.external_attr >> 16) != 0o100755 or
                archive.read(entry) != contents or (resource.external_attr >> 16) != 0o100644 or
                archive.read(resource) != icon):
            raise ValueError('Broken application bundle')
    print(target.name, target.stat().st_size)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--go', default='go')
    args = parser.parse_args()
    (ROOT / 'dist').mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(prefix='starletter-mac-') as directory:
        bundle(args.go, Path(directory))
