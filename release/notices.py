# Writes the licence texts of every Go module that goes into the Windows program. python3 -I release/notices.py <folder>
import glob, json, os, subprocess, sys

env = dict(os.environ, GOOS='windows', GOARCH='amd64')
go = os.environ.get('GO', 'go')
fmt = '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}'
out = subprocess.run([go, 'list', '-deps', '-f', fmt, './...'], cwd=sys.argv[1], env=env, check=True, capture_output=True, text=True).stdout
print('# Third-party notices\n')
print('Duskgrass includes the software below. The page also uses xterm.js (MIT) and the VT323 type (SIL Open Font License), licences beside them in `web/vendor`, the page a phone opens uses TweetNaCl.js (public domain), and program '
      'marks from Simple Icons (CC0; the logos remain their owners\' trademarks).\n')
goroot = subprocess.run([go, 'env', 'GOROOT'], cwd=sys.argv[1], env=env, check=True, capture_output=True, text=True).stdout.strip()
print('## Go standard library and runtime\n\n```\n' + open(os.path.join(goroot, 'LICENSE'), encoding='utf-8').read().rstrip() + '\n```\n')
print('## Time zone names (agenda/zones.go)\n\nMade from the Windows zone list of tzlocal (MIT), itself made from Unicode CLDR (Unicode licence).\n\n```\nCopyright 2011-2017 Lennart Regebro\n\n'
      'Permission is hereby granted, free of charge, to any person obtaining a copy of this software and associated documentation files (the "Software"), to deal in the Software '
      'without restriction, including without limitation the rights to use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies of the Software, and to permit '
      'persons to whom the Software is furnished to do so, subject to the following conditions:\n\nThe above copyright notice and this permission notice shall be included in all '
      'copies or substantial portions of the Software.\n\nTHE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE '
      'WARRANTIES OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR '
      'OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.\n```\n')
missing = []
for line in sorted(set(filter(None, out.split('\n')))):
    path, version, folder = line.split(' ', 2)
    texts = sorted(f for p in ('LICEN[CS]E*', 'COPYING*', 'NOTICE*') for f in glob.glob(os.path.join(folder, p)) if os.path.isfile(f))
    if not texts:
        missing.append(path)
    print(f'## {path} {version}\n')
    for t in texts:
        print('```\n' + open(t, encoding='utf-8', errors='replace').read().rstrip() + '\n```\n')
sites = os.path.join(sys.argv[1], 'footprint', 'LICENSES.md')
if os.path.isfile(sites):
    print('## The lists of sites in the digital profile\n\n' + open(sites, encoding='utf-8').read().rstrip() + '\n')
hear = os.path.join(sys.argv[1], 'hear', 'NOTICE')
if os.path.isfile(hear):
    print('## The speech engine for dictation\n\n```\n' + open(hear, encoding='utf-8').read().rstrip() + '\n```\n\nThe full licence texts are in `data\\hear\\LICENSES.txt`, put there when dictation is first used.\n')
if missing:
    sys.exit('no licence file in: ' + ', '.join(missing))
