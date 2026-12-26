package shop

import "testing"

const found = "\x1b[?25l\r   - \r                    \rName                      Id                           Version  Match\n" +
	"---------------------------------------------------------------------\n" +
	"VLC media player          VideoLAN.VLC                 3.0.21   Moniker: vlc\n" +
	"プレーヤー Player         Example.Player               1.0\n" +
	"Long                      Example.Very.Long.Name.That… 2.0      Tag: vlc\n" +
	"<additional entries truncated due to result limit>\n"

func TestTable(t *testing.T) {
	r := Table(found)
	if len(r) != 3 || r[0] != (Row{"VLC media player", "VideoLAN.VLC", "3.0.21", "Moniker: vlc", false}) || r[1].Name != "プレーヤー Player" || r[1].ID != "Example.Player" || r[1].Version != "1.0" || !r[2].Cut || r[2].ID != "Example.Very.Long.Name.That" {
		t.Errorf("%+v", r)
	}
	up := "Name   Id          Version Available\r\n-------------------------------------\r\nGit    Git.Git     2.1     2.2\r\n1 upgrades available.\r\n\r\nThe following packages have an upgrade\r\nName Id Version Available\r\n---------\r\nX    Y.Y 1 2\r\n"
	if r := Table(up); len(r) != 1 || r[0].More != "2.2" {
		t.Errorf("%+v", r)
	}
	for _, s := range []string{"", "No package found.", "--------", "a\n--------\nb", "Name Id Version\n--------\n--x y z\n"} {
		if r := Table(s); len(r) > 0 {
			t.Errorf("%q %+v", s, r)
		}
	}
}

func TestShow(t *testing.T) {
	a := Show("Found VLC media player [VideoLAN.VLC]\nVersion: 3.0.21\nPublisher: VideoLAN\nPublisher Url: https://x.example/a.exe\nDescription:\n  Version: a lie: yes\nLicense: GPL-2.0\nInstaller:\n  Installer Type: exe\n  Installer Url: https://get.example/vlc/win64\n", "VideoLAN.VLC")
	if a != (About{"VLC media player", "3.0.21", "VideoLAN", "GPL-2.0", "https://get.example/vlc/win64"}) {
		t.Errorf("%+v", a)
	}
	if a := Show("Gefunden Ding [A.B]\nInstallationsprogramm:\n  Url: https://get.example/a.MSI\n", "A.B"); a.URL == "" || a.Name != "Ding" {
		t.Errorf("%+v", a)
	}
	if a := Show("  Installer Url: http://get.example/a.exe\n  Installer Url: https://me:pw@get.example/a.exe", "x"); a.URL != "" {
		t.Error(a)
	}
}

func TestSplit(t *testing.T) {
	for c, want := range map[string][2]string{
		`"C:\A b\un.exe" /S`:            {`C:\A b\un.exe`, "/S"},
		`C:\A b\un.exe /S /x "y z"`:     {`C:\A b\un.exe`, `/S /x "y z"`},
		`C:\a.exe.old\un.exe`:           {`C:\a.exe.old\un.exe`, ""},
		`MsiExec.exe /I{123}`:           {`MsiExec.exe`, "/I{123}"},
		`rundll32 dfshim.dll,ShArpMain`: {"", ""},
		``:                              {"", ""},
	} {
		if e, a := Split(c); e != want[0] || a != want[1] {
			t.Errorf("%q: %q %q", c, e, a)
		}
	}
}

func TestKeep(t *testing.T) {
	for n, keep := range map[string]bool{"Microsoft Edge WebView2 Runtime": true, "Microsoft Visual C++ 2022 X64": true, "NVIDIA Graphics Driver 600.1": true, "BattlEye Uninstall": true, "VLC media player": false, "Zen Browser": false, "Steam": false} {
		if (Keep(n, "") != "") != keep {
			t.Error(n)
		}
	}
	if StoreKeep("Microsoft.WindowsTerminal_8wekyb3d8bbwe") == "" || StoreKeep("SpotifyAB.SpotifyMusic_zpdnekdrzrea0") != "" || StoreKeep("odd") == "" {
		t.Error("store")
	}
}

func TestGoodID(t *testing.T) {
	for s, ok := range map[string]bool{"Git.Git": true, "Notepad++.Notepad++": true, "--override": false, "a b": false, "": false, "a|b": false, `a"b`: false} {
		if GoodID(s) != ok {
			t.Error(s)
		}
	}
}

func TestWhy(t *testing.T) {
	if n, w := Why(0); n+w != "" {
		t.Error("0")
	}
	if _, w := Why(1602); w != "It was cancelled" {
		t.Error(w)
	}
	if _, w := Why(77); w == "" {
		t.Error("unknown numbers are failures")
	}
}

func FuzzTable(f *testing.F) {
	f.Add(found)
	f.Fuzz(func(t *testing.T, s string) {
		for _, r := range Table(s) {
			if !r.Cut && !GoodID(r.ID) {
				t.Error(r)
			}
		}
		Show(s, "a")
		Split(s)
	})
}
