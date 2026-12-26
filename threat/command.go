// Package threat looks for clear warning signs with fixed rules. Nothing here acts, and nothing here asks an AI: what is
// found is put to the person, who decides.
package threat

import (
	"encoding/base64"
	"regexp"
	"strings"
	"sync"
	"unicode/utf16"
)

// re is a rule that is built when it is first looked for, so that rules nobody asks for cost nothing at start.
func re(s string) func() *regexp.Regexp {
	return sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`(?is)` + s) })
}

var (
	// words that fetch something from the net
	fetches = re(`https?://|\\\\[\w.-]+@|\bdownload(string|file|data)\b|\b(invoke-webrequest|invoke-restmethod|iwr|irm|curl|wget|start-bitstransfer)\b|net\.webclient|\bbitsadmin\b.+/transfer|certutil(\.exe)?.+-urlcache`)
	// and ways of running it at once
	runs = re(`\b(iex|invoke-expression)\b|\|\s*(cmd|powershell|pwsh|sh|bash)\b|\bstart-process\b|\bsaps\b|;\s*&\s*\$|&&\s*(start\s|\S+\.(exe|bat|cmd|ps1|vbs|hta|scr)\b)|\brundll32\b|\bstart\s+\S*\.(exe|bat|cmd|vbs|hta|scr)\b|\.run\(|\binvoke-item\b|\bcall\s+\S+\.(bat|cmd)\b`)

	mshta    = re(`\bmshta(\.exe)?["']?\s+["']?(https?:|javascript:|vbscript:|\\\\)`)
	scriptly = re(`\b(regsvr32)(\.exe)?\b.+/i:\s*["']?https?:|\b(rundll32)(\.exe)?\b.+(javascript:|\\\\[\w.-]+@)|\bmsiexec(\.exe)?\b.+/(i|package)\s*["']?https?:`)
	encoded  = re(`\b(powershell|pwsh)(\.exe)?\b.*?\s[-/]e(n(c(o(d(e(d(c(o(m(m(a(n(d)?)?)?)?)?)?)?)?)?)?)?)?|c)?\s+["']?([A-Za-z0-9+/]{24,}={0,2})`)
	hidden   = re(`\b(powershell|pwsh)(\.exe)?\b.*[-/]w(in(dowstyle)?)?\s+(h|hidden|1)\b`)
	// what takes the way back away, as ransomware does first
	noWayBack = re(`vssadmin(\.exe)?\s+delete\s+shadows|wmic(\.exe)?\s+shadowcopy\s+delete|wbadmin(\.exe)?\s+delete\s+(catalog|systemstatebackup)|bcdedit(\.exe)?.+recoveryenabled\s+no|cipher(\.exe)?\s+/w:|win32_shadowcopy.+(delete|remove-)`)
	// what switches protection off
	unguards = re(`(set|add)-mppreference.+(-disable\w+\s+(\$true|1)|-exclusion(path|process|extension))|netsh\s+advfirewall\s+set\s+\S+\s+state\s+off`)
	// what reads saved sign-ins out of memory or the registry
	steals = re(`sekurlsa::|lsadump::|invoke-mimikatz|comsvcs(\.dll)?["']?[ ,]+(#24|minidump)|procdump\S*\s.*lsass|reg(\.exe)?\s+save\s+hk(lm|ey_local_machine)\\(sam|security)`)
)

// decoded is the script behind -EncodedCommand, or "".
func decoded(cmd string) string {
	m := encoded().FindStringSubmatch(cmd)
	if m == nil {
		return ""
	}
	s := m[len(m)-1]
	b, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(s, "="))
	if err != nil || len(b) < 8 || len(b)%2 != 0 {
		return ""
	}
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = uint16(b[2*i]) | uint16(b[2*i+1])<<8
	}
	return string(utf16.Decode(u))
}

// Command says why a command line is a warning sign, in plain words, or "".
func Command(cmd string) string {
	if len(cmd) > 32<<10 {
		cmd = cmd[:32<<10]
	}
	clean := strings.NewReplacer("^", "", "`", "").Replace(cmd) // letters put in to get past rules like these
	if in := decoded(clean); in != "" {
		if why := Command(in); why != "" {
			return why
		}
		if hidden().MatchString(clean) {
			return "It runs a hidden script that is written so that it can't be read"
		}
	}
	switch {
	case noWayBack().MatchString(clean):
		return "It deletes the copies Windows keeps for getting files back"
	case steals().MatchString(clean):
		return "It reads saved passwords out of Windows"
	case unguards().MatchString(clean):
		return "It switches Windows' protection off, or tells it to look away"
	case mshta().MatchString(clean) || scriptly().MatchString(clean):
		return "It runs a program straight from the internet through one of Windows' own tools"
	case fetches().MatchString(clean) && runs().MatchString(clean):
		return "It downloads something from the internet and runs it at once"
	}
	return ""
}
