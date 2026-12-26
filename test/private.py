# Looks for private words in a build before it goes to a PC. python3 test/private.py Duskgrass-dev.exe word word ...
import re, sys
d = open(sys.argv[1], 'rb').read(); found = 0
for t in (d, d[::2], d[1::2]):
    for w in sys.argv[2:]:
        for m in re.finditer(re.escape(w.encode()), t, re.I): found += 1; print(w, re.sub(rb'[^\x20-\x7e]', b'.', t[max(0, m.start() - 25):m.end() + 25]).decode())
print('found', found); sys.exit(found > 0)
