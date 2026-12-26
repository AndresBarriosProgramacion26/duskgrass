//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"field/setup"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

/* Duskgrass.exe --install puts it in the person's own programs, with no administrator, a Start menu entry and a line in
   Windows' list of installed apps. Running a newer download with the same switch is the update. --uninstall takes out
   what these put there, and Duskgrass's data. --quiet says and asks nothing. */

const uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\Duskgrass`

func installDir() (string, error) {
	p, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, windows.KF_FLAG_CREATE)
	return filepath.Join(p, "Programs", title), err
}

func shortcutPath() (string, error) {
	p, err := windows.KnownFolderPath(windows.FOLDERID_Programs, windows.KF_FLAG_CREATE)
	return filepath.Join(p, title+".lnk"), err
}

// closeRunning asks a Duskgrass that runs to stop, and waits until it has.
func closeRunning() error {
	there := func() bool {
		m, err := windows.OpenMutex(windows.SYNCHRONIZE, false, u16(oneOnly()))
		if err == nil {
			windows.CloseHandle(m)
		}
		return err == nil
	}
	if e, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, u16(quitEvent())); err == nil {
		windows.SetEvent(e)
		windows.CloseHandle(e)
	}
	for i := 0; i < 100 && there(); i++ {
		time.Sleep(200 * time.Millisecond)
	}
	if there() {
		return errors.New("Duskgrass is still running. Close it and try again")
	}
	return nil
}

// closeOthers ends what else runs from the installed program, such as its browser or a bridge to an AI: each holds the
// file, so it can neither be replaced nor removed. A window is asked to close first.
func closeOthers(dir string) {
	ours := func() (pids []uint32) {
		s, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
		if err != nil {
			return nil
		}
		defer windows.CloseHandle(s)
		e := windows.ProcessEntry32{}
		e.Size = uint32(unsafe.Sizeof(e))
		for err = windows.Process32First(s, &e); err == nil; err = windows.Process32Next(s, &e) {
			if e.ProcessID != uint32(os.Getpid()) && strings.EqualFold(filepath.Dir(pathOf(e.ProcessID)), dir) {
				pids = append(pids, e.ProcessID)
			}
		}
		return pids
	}
	left := ours()
	for _, w := range topWindows() {
		var pid uint32
		windows.GetWindowThreadProcessId(w, &pid)
		if slices.Contains(left, pid) {
			call(user32.NewProc("PostMessageW"), uintptr(w), 0x10, 0, 0) // WM_CLOSE
		}
	}
	for i := 0; i < 25 && len(left) > 0; i++ {
		time.Sleep(200 * time.Millisecond)
		left = ours()
	}
	for _, pid := range left {
		if p, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, pid); err == nil {
			windows.TerminateProcess(p, 0)
			windows.CloseHandle(p)
		}
	}
}

func install() (string, error) {
	dir, err := installDir()
	if err != nil {
		return "", err
	}
	from, err := os.Executable()
	if err != nil {
		return "", err
	}
	if err := closeRunning(); err != nil {
		return "", err
	}
	closeOthers(dir)
	var exe string
	for i := 0; ; i++ { // its guard lets go of the file a moment after it has closed
		if exe, err = setup.Put(from, dir); err == nil {
			break
		}
		if i == 25 {
			return "", fmt.Errorf("Could not copy it into %s: %w", dir, err)
		}
		time.Sleep(200 * time.Millisecond)
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, uninstallKey, registry.SET_VALUE)
	if err != nil {
		return "", errors.New("Windows did not allow that. Open the setup again to retry.")
	}
	defer k.Close()
	for name, value := range map[string]string{"DisplayName": title, "Publisher": title, "InstallLocation": dir, "DisplayIcon": exe + ",0",
		"UninstallString": `"` + exe + `" --uninstall`, "QuietUninstallString": `"` + exe + `" --uninstall --quiet`} {
		if err := k.SetStringValue(name, value); err != nil {
			return "", errors.New("Windows did not allow that. Open the setup again to retry.")
		}
	}
	if version != "" { // only a released build has one; package managers read it
		if err := k.SetStringValue("DisplayVersion", strings.TrimPrefix(version, "v")); err != nil {
			return "", errors.New("Windows did not allow that. Open the setup again to retry.")
		}
	}
	k.SetDWordValue("NoModify", 1)
	k.SetDWordValue("NoRepair", 1)
	// whoever had it starting with Windows gets the installed one from now on
	if run, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE|registry.SET_VALUE); err == nil {
		if _, _, err := run.GetStringValue(title); err == nil {
			run.SetStringValue(title, `"`+exe+`" --wallpaper --signin`)
		}
		run.Close()
	}
	link, err := shortcutPath()
	if err == nil {
		err = makeShortcut(link, exe)
	}
	if err != nil {
		return "", errors.New("Installed, but the Start menu entry could not be made")
	}
	return exe, nil
}

// makeShortcut has Windows' own script host write the .lnk. The paths go over in the environment, never in the script.
func makeShortcut(link, exe string) error {
	shell := filepath.Join(os.Getenv("SystemRoot"), `System32\WindowsPowerShell\v1.0\powershell.exe`)
	c := exec.Command(shell, "-NoProfile", "-NonInteractive", "-Command",
		"$s = (New-Object -ComObject WScript.Shell).CreateShortcut($env:DG_LINK); $s.TargetPath = $env:DG_EXE; $s.WorkingDirectory = Split-Path $env:DG_EXE; $s.Save()")
	c.Env = append(os.Environ(), "DG_LINK="+link, "DG_EXE="+exe)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	stop := time.AfterFunc(40*time.Second, func() {
		if c.Process != nil {
			c.Process.Kill()
		}
	})
	defer stop.Stop()
	return c.Run()
}

// removeAll removes everything but the program files, which are in use. It returns what deletes them, to be called
// last: that waits only a moment for this process to end, and a message box still open would outlast it.
func removeAll() (clear func() error, err error) {
	dir, err := installDir()
	if err != nil {
		return nil, err
	}
	if err := closeRunning(); err != nil {
		return nil, err
	}
	closeOthers(dir)
	// Windows goes back first. The note of how it was is in the data folder, so nothing goes until this has worked.
	if err := allBack(); err != nil {
		return nil, fmt.Errorf("Nothing was removed, because the parts of Windows you switched off did not all go back: %w", err)
	}
	var failed []string
	if browserListed() && listBrowser(false) != nil {
		failed = append(failed, "its place in the list of browsers")
	}
	// what Settings can have switched on
	for _, off := range []struct{ name, what string }{{"start", "starting with Windows"}, {"files", "the Open with list"}} {
		if setOption(off.name, "off") != nil {
			failed = append(failed, off.what)
		}
	}
	if link, err := shortcutPath(); err == nil {
		os.Remove(link)
	}
	if err := registry.DeleteKey(registry.CURRENT_USER, uninstallKey); err != nil && err != registry.ErrNotExist {
		failed = append(failed, "the line in Installed apps")
	}
	for i := 0; ; i++ { // the web view keeps its files open a moment after it has closed
		if err = os.RemoveAll(filepath.Join(dir, "data")); err == nil {
			break
		}
		if i == 50 {
			failed = append(failed, "its data folder, "+filepath.Join(dir, "data"))
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	// A program cannot delete itself, so a command does it a moment after this one has ended. It names each file, and
	// takes the folder only if nothing else is left in it.
	var del []string
	for _, f := range setup.Own(dir) {
		del = append(del, `del /f /q "`+f+`"`)
	}
	clear = func() error {
		if len(del) == 0 {
			return nil
		}
		c := exec.Command(filepath.Join(os.Getenv("SystemRoot"), `System32\cmd.exe`))
		c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW,
			CmdLine: `cmd /d /c ping -n 4 127.0.0.1 >nul & ` + strings.Join(del, " & ") + ` & rmdir "` + dir + `"`}
		c.Dir = os.TempDir() // not inside the folder that is to go
		if err := c.Start(); err != nil {
			return fmt.Errorf("The program files in %s were not removed: %w", dir, err)
		}
		return nil
	}
	if len(failed) > 0 {
		return clear, errors.New("Not all of Duskgrass was removed: " + strings.Join(failed, "; "))
	}
	return clear, nil
}

// setUp runs one of the two switches and ends the program.
func setUp(remove, quiet bool) {
	say := func(head, text string) {
		if _, shown := setupScreen(head, text, []string{"Close"}, 0); !shown {
			windows.MessageBox(0, u16(strings.TrimSpace(head+". "+text)), u16(title), windows.MB_ICONINFORMATION)
		}
	}
	wrong := func(err error) {
		if _, shown := setupScreen("That didn’t finish", err.Error(), []string{"Close"}, 0); !shown {
			windows.MessageBox(0, u16(err.Error()), u16(title), windows.MB_ICONERROR)
		}
	}
	var exe string
	var err error
	var clear func() error
	last := func() { // the program files go once nothing more is shown
		if clear == nil {
			return
		}
		if err := clear(); err != nil {
			if quiet {
				fmt.Fprintln(os.Stderr, err)
			} else {
				wrong(err)
			}
			os.Exit(1)
		}
	}
	if remove {
		if !quiet && !agreed("Remove Duskgrass?", "Duskgrass, its settings and its data go from this PC. Anything you switched off in Windows with it comes back on first. This can’t be undone.", "Remove", "Keep it", true) {
			return
		}
		clear, err = removeAll()
	} else {
		exe, err = install()
	}
	switch {
	case err != nil && quiet:
		fmt.Fprintln(os.Stderr, err)
		last()
		os.Exit(1)
	case err != nil:
		wrong(err)
		last()
		os.Exit(1)
	case remove && !quiet:
		say("Duskgrass was removed", "Anything you switched off in Windows with it is back on.")
	case !remove && !quiet:
		call(user32.NewProc("AllowSetForegroundWindow"), ^uintptr(0)) // the answer here was in front, so the new window may be too
		exec.Command(exe).Start()
	}
	last()
}

// agreed asks in Duskgrass's own window, or in a Windows box where there is none. Closing it is a no.
func agreed(head, text, yes, no string, preferNo bool) bool {
	focus := 0
	if preferNo {
		focus = 1
	}
	if picked, shown := setupScreen(head, text, []string{yes, no}, focus); shown {
		return picked == 0
	}
	flags := uint32(windows.MB_YESNO | windows.MB_ICONQUESTION)
	if preferNo {
		flags |= windows.MB_DEFBUTTON2
	}
	const idYes = 6
	r, _ := windows.MessageBox(0, u16(head+" "+text), u16(title), flags)
	return r == idYes
}

// offerInstall is what a release download does when it is opened: it asks, and only a yes installs.
func offerInstall() {
	head, text, yes := "Install Duskgrass?", "It installs for your account only and needs no administrator. Windows stays as it is, and you can remove Duskgrass from Installed apps.", "Install"
	if dir, err := installDir(); err == nil && exists(filepath.Join(dir, title+".exe")) {
		head, text, yes = "Update Duskgrass?", "This download replaces the Duskgrass you have. Your settings and data stay.", "Update"
	}
	if agreed(head, text, yes, "Not now", false) {
		setUp(false, false)
	}
}
