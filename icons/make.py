# Makes simple.json.gz, the table of program logos, from Simple Icons (CC0, https://simpleicons.org).
#   npm pack simple-icons@16.41.0, unpack, then: python3 icons/make.py <folder>/package
# Logos whose own entry names a licence other than CC0 are left out.
import gzip, json, pathlib, re, sys, unicodedata

src = pathlib.Path(sys.argv[1])
data = json.loads((src / 'data/simple-icons.json').read_text('utf-8'))
table = {}

def key(s):  # the same as key() in icons.go
    return ''.join(c for c in s.lower() if c.isalnum())

entries = data if isinstance(data, list) else data['icons']
for e in entries:
    if e.get('license', {}).get('type', 'CC0-1.0') != 'CC0-1.0':
        continue
    f = src / 'icons' / (e['slug'] + '.svg')
    d = re.search(r' d="([^"]+)"', f.read_text('utf-8')).group(1)
    for name in [e['title'], *e.get('aliases', {}).get('aka', [])]:
        if len(key(name)) > 1:
            table.setdefault(key(name), d)
out = json.dumps(table, sort_keys=True, separators=(',', ':')).encode()
pathlib.Path(__file__).with_name('simple.json.gz').write_bytes(gzip.compress(out, 9, mtime=0))
print(len(table), 'names')
