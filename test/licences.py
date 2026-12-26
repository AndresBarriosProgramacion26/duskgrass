# Fails on anything shipped under a licence the project has not accepted, or that nobody has named a licence for:
# the Go modules inside each program, fonts, pictures and other files, the speech engine's files, and whatever the
# program downloads. python3 -I test/licences.py <repository or public copy>    (needs go)
import fnmatch, glob, gzip, os, re, subprocess, sys

root = os.path.abspath(sys.argv[1] if len(sys.argv) > 1 else '.')
bad = []
listed = {'accept': [], 'file': [], 'hear': [], 'fetch': [], 'module': []}
for line in open(os.path.join(root, 'release/licences.txt'), encoding='utf-8'):
    w = line.split()
    if w and not w[0].startswith('#'):
        listed[w[0]].append(w[1:] if w[0] != 'accept' else w[1])
accepted = set(listed['accept'])

def kind(text):
    """Which licence a licence text is, or None when it is not one that is known here."""
    t = ' '.join(text.split()).lower()
    head = t[:600]
    for word, name in (('gnu affero general public', 'AGPL'), ('gnu lesser general public', 'LGPL'), ('gnu general public', 'GPL'), ('mozilla public license', 'MPL-2.0')):
        if word in head:
            return name
    if 'apache license' in t and 'version 2.0' in t:
        return 'Apache-2.0'
    if 'redistribution and use in source and binary forms' in t:
        return 'BSD-3-Clause' if 'neither the name' in t or 'may not be used to endorse' in t else 'BSD-2-Clause'
    if 'permission is hereby granted, free of charge' in t:
        return 'MIT'
    if 'permission to use, copy, modify, and/or distribute' in t or 'permission to use, copy, modify, and distribute' in t:
        return 'ISC' if 'copyright notice' in t else '0BSD'
    if "'as-is'" in t and 'altered source versions' in t:
        return 'Zlib'
    if 'free and unencumbered software released into the public domain' in t:
        return 'Unlicense'
    if 'cc0 1.0' in t:
        return 'CC0-1.0'
    return None

# the Go modules inside every program that is shipped
go = os.environ.get('GO', 'go')
env = dict(os.environ, GOOS='windows', GOARCH='amd64')
seen = set()
for module_dir in ('.', 'hear'):
    at = os.path.join(root, module_dir)
    if not os.path.isfile(os.path.join(at, 'go.mod')):
        continue
    run = subprocess.run([go, 'list', '-deps', '-f', '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}', './...'],
                         cwd=at, env=dict(env, CGO_ENABLED='1'), capture_output=True, text=True)
    if run.returncode:
        bad.append(f'{module_dir}: go list failed: {run.stderr.strip()[:300]}')
        continue
    for line in sorted(set(filter(None, run.stdout.split('\n')))):
        path, version, folder = line.split(' ', 2)
        if path in seen:
            continue
        seen.add(path)
        texts = [f for p in ('LICEN[CS]E*', 'COPYING*') for f in glob.glob(os.path.join(folder, p)) if os.path.isfile(f)]
        found = {kind(open(f, encoding='utf-8', errors='replace').read()) for f in texts}
        if not texts:
            bad.append(f'module {path}: no licence file')
        elif None in found:
            bad.append(f'module {path}: a licence that is not recognised')
        elif found - accepted - {lic for lic, name in listed['module'] if name == path}:
            bad.append(f'module {path}: {", ".join(sorted(found - accepted))} is not accepted')

# files that are not source text
ASSETS = re.compile(r'\.(png|jpe?g|gif|webp|ico|svg|mp4|webm|wav|mp3|ogg|woff2?|ttf|otf|dll|exe|so|bin|onnx|gguf|safetensors|zip|gz|bz2|xz|7z|jar|wasm|traineddata|dat)$', re.I)
if os.path.isdir(os.path.join(root, '.git')):
    files = subprocess.run(['git', 'ls-files', '-co', '--exclude-standard'], cwd=root, capture_output=True, text=True, check=True).stdout.split('\n')
else:
    files = [os.path.relpath(os.path.join(d, f), root).replace(os.sep, '/') for d, _, fs in os.walk(root) for f in fs]
for f in filter(ASSETS.search, files):
    if f.startswith('test/') or '/testdata/' in f or f.startswith('hearkit/files/') or not os.path.isfile(os.path.join(root, f)):
        continue
    names = [lic for lic, pattern in listed['file'] if fnmatch.fnmatch(f, pattern)]
    if not names:
        bad.append(f'file {f}: no line in release/licences.txt')
    elif names[0] not in accepted:
        bad.append(f'file {f}: {names[0]} is not accepted')

# the speech engine, when it has been built
for f in glob.glob(os.path.join(root, 'hearkit/files/*.gz')):
    name = os.path.basename(f)
    names = [lic for lic, n in listed['hear'] if n == name]
    if not names or names[0] not in accepted:
        bad.append(f'speech engine {name}: {"no line in release/licences.txt" if not names else names[0] + " is not accepted"}')
    # eSpeak NG (GPL-3.0) comes inside the engine's DLLs when they are built with text to speech
    if name.endswith('.dll.gz') and re.search(rb'(?<![a-z])espeak', gzip.open(f).read().lower()):
        bad.append(f'speech engine {name}: holds eSpeak NG, which is GPL-3.0')

# what the program fetches
FETCH = re.compile(r'https://[^\s"\'`)]*(?:/releases/download/|huggingface\.co/)[^\s"\'`)]+|[\w.-]+/[\w.-]+/resolve/[0-9a-f]{40}|docker\.io/[\w./-]+|ghcr\.io/[\w./-]+')
for f in files:
    if not re.search(r'\.(go|js|sh|ps1|py|ya?ml|json)$', f) or f.startswith(('test/', 'web/vendor/')) or f.endswith('_test.go') or not os.path.isfile(os.path.join(root, f)):
        continue
    for found in FETCH.findall(open(os.path.join(root, f), encoding='utf-8', errors='replace').read()):
        if found != 'https://huggingface.co/' and not any(part in found for _, part in listed['fetch']):
            bad.append(f'{f}: fetches {found}, which has no line in release/licences.txt')

for b in sorted(set(bad)):
    print(b)
print('licences:', len(seen), 'modules,', 'all accepted' if not bad else f'{len(set(bad))} not accepted')
sys.exit(1 if bad else 0)
