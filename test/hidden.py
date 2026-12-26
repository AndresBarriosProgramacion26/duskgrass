# Fails on two things a stranger can slip into a change. Characters a reader cannot see: they can reorder a line, or hide
# orders to an AI in it. Write them as escapes (\u202e) where a test needs one. And files that give orders to, or run
# code in, the reviewer's own AI tool or editor. python3 -I test/hidden.py
import os, re, subprocess, sys

bad = re.compile('[\u00ad\u061c\u200b-\u200f\u2060-\u2064\u2066-\u2069\u202a-\u202e\ufeff\ufe00-\ufe0f'
                 '\U000e0000-\U000e007f\U000e0100-\U000e01ef]')
tools = re.compile(r'(^|/)(claude(\.local)?\.md|agents\.md|gemini\.md|\.cursorrules|\.windsurfrules|\.mcp\.json|'
                   r'copilot-instructions\.md|(\.claude|\.cursor|\.vscode|\.devcontainer|\.gemini|\.codex|\.idea)(/.*)?)$', re.I)
ours = {'AGENTS.md', 'release/public/AGENTS.md'}
skip = ('web/vendor/', 'node_modules/', '.git/')   # by exact path: a folder of the same name elsewhere is read

root = sys.argv[1] if len(sys.argv) > 1 else '.'
try:   # in a clone, what is committed; a contributor's own untracked settings are theirs
    paths = subprocess.check_output(['git', '-C', root, 'ls-files', '-z'], stderr=subprocess.DEVNULL).decode().split('\0')
except (OSError, subprocess.CalledProcessError):
    paths = [os.path.relpath(os.path.join(b, f), root).replace(os.sep, '/') for b, _, fs in os.walk(root) for f in fs]
found = 0
for rel in paths:
    path = os.path.join(root, rel)
    if not rel or rel.startswith(skip) or not os.path.isfile(path):
        continue
    if tools.search(rel) and rel not in ours:
        found += 1
        print(f'{rel}: a file that steers an AI tool or editor')
    with open(path, 'rb') as h:
        data = h.read()
    if b'\0' in data:   # pictures and the like
        continue
    text = data.decode('utf-8', 'replace').removeprefix('\ufeff')   # a mark at the very start is only the encoding
    for n, line in enumerate(text.split('\n'), 1):
        for c in sorted(set(bad.findall(line))):
            found += 1
            print(f'{rel}:{n}: unseen character U+{ord(c):04X}')
print('hidden things found:', found)
sys.exit(found > 0)
