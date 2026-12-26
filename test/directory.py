# Makes footprint/directory.json.gz from two open lists, unpacked beside each other:
#   python3 -I test/directory.py <jdm checkout> <datenanfragen/data checkout>
# justdeleteme (MIT, github.com/jdm-contrib/jdm): where an account is closed. datenanfragen (CC0): where to write.
import glob, gzip, json, sys
from urllib.parse import urlsplit

jdm, dan = sys.argv[1], sys.argv[2]
out = {}

def host(u):
    h = (urlsplit(u if '://' in u else 'https://' + u).hostname or '').lower()
    return h[4:] if h.startswith('www.') else h

def mail(s):
    s = (s or '').strip()
    return s if s.count('@') == 1 and all(c.isalnum() or c in '@._+-' for c in s) else ''

for s in json.load(open(jdm + '/_data/sites.json', encoding='utf-8')):
    link = s.get('url', '')
    if not link.startswith('https://'):
        link = ''
    for d in s.get('domains', []):
        d = d.lower().removeprefix('www.')
        out.setdefault(d, {'n': s['name'], 'u': link, 'h': s.get('difficulty', ''), 'm': mail(s.get('email'))})

for f in sorted(glob.glob(dan + '/companies/*.json')):
    c = json.load(open(f, encoding='utf-8'))
    d, m = host(c.get('web', '')), mail(c.get('email'))
    if not d or not m or '.' not in d:
        continue
    e = out.setdefault(d, {'n': c.get('name', d), 'u': '', 'h': '', 'm': ''})
    e['p'] = m  # the address for privacy requests

out = {d: {k: v for k, v in e.items() if v} for d, e in sorted(out.items())}
with open('footprint/directory.json.gz', 'wb') as f:
    f.write(gzip.compress(json.dumps(out, separators=(',', ':'), ensure_ascii=False).encode(), 9, mtime=0))
print(len(out), 'sites')
