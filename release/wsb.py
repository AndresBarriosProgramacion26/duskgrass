# Makes the Windows Sandbox file from release/demo/sandbox.ps1. python3 -I release/wsb.py <ps1> <owner/name> <out.wsb>
import re, sys
from xml.sax.saxutils import escape

ps1, repo, out = sys.argv[1:4]
if not re.fullmatch(r'[\w.-]+/[\w.-]+', repo):
    sys.exit('not an owner/name: ' + repo)
lines = [l.strip() for l in open(ps1, encoding='utf-8') if l.strip() and not l.startswith('#')]
if any('"' in l or '#' in l for l in lines):
    sys.exit('sandbox.ps1 has a double quote or a comment on a line of code')
# one line: a statement ends with ";" unless it opens a block
script = ''.join(l + (' ' if l.endswith('{') else '; ') for l in lines).replace('REPO', repo).replace('; } catch', ' } catch').rstrip('; ')
command = 'cmd.exe /c start powershell.exe -NoProfile -ExecutionPolicy Bypass -Command "%s"' % script
open(out, 'w', encoding='utf-8', newline='\r\n').write(f'''<Configuration>
  <!-- Duskgrass in Windows Sandbox. It downloads the newest release from github.com/{repo}, checks it and runs it.
       No folder of yours is shared with it and it cannot read your clipboard. Closing the window removes everything. -->
  <MemoryInMB>4096</MemoryInMB>
  <ClipboardRedirection>Disable</ClipboardRedirection>
  <LogonCommand>
    <Command>{escape(command)}</Command>
  </LogonCommand>
</Configuration>
''')
