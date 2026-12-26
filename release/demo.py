# Makes the in-browser demo from the program's own page. python3 -I release/demo.py <source folder> <out folder>
import os, shutil, sys

src, out = sys.argv[1], sys.argv[2]
mine, app = os.path.join(src, 'release', 'demo'), os.path.join(out, 'app')
shutil.copytree(os.path.join(src, 'web'), app, dirs_exist_ok=True)
for name in ('demo.js', 'after.js', 'narrow.css'):
    shutil.copy(os.path.join(mine, name), os.path.join(app, name))
shutil.copy(os.path.join(mine, 'page.html'), os.path.join(out, 'index.html'))
shutil.copy(os.path.join(mine, 'try.js'), os.path.join(out, 'try.js'))
os.remove(os.path.join(app, 'bar.html'))
page = open(os.path.join(app, 'index.html'), encoding='utf-8').read()


def put(before, text):
    global page
    if page.count(before) != 1:
        sys.exit('the page has changed: no single ' + before)
    page = page.replace(before, text + before)


put('<title>', '<meta name="viewport" content="width=device-width, initial-scale=1">\n')
put('<body>', '<link rel="stylesheet" href="narrow.css">\n')
put('<script src="health.js">', '<script src="demo.js"></script>\n')
put('</body>', '<script src="after.js" defer></script>\n')
open(os.path.join(app, 'index.html'), 'w', encoding='utf-8', newline='\n').write(page)
os.makedirs(os.path.join(app, 'map'), exist_ok=True)
with open(os.path.join(app, 'map', 'index.html'), 'w', encoding='utf-8') as f:
    f.write('<!doctype html><html lang="en"><meta charset="utf-8"><title>PC map</title><body style="margin:0;display:grid;place-items:center;height:100vh;'
            'background:#12060a;color:#d9dcea;font:300 18px system-ui"><p>The PC map is drawn from your own hardware, so the demo has none.</p>')
