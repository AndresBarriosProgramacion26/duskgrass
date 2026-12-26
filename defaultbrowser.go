//go:build windows

package main

// Duskgrass as the browser Windows opens links with. It only puts itself on the list; choosing it is the person's, on
// Windows' own page, because Windows guards that choice and Duskgrass does not get round it.

import (
	"errors"

	"golang.org/x/sys/windows/registry"
)

const (
	linkID      = "DuskgrassPage"
	browserName = "Duskgrass browser"
	browserRoot = `Software\DuskgrassBrowser` // apart from the files area's own keys, so that either can go alone
	browserCan  = browserRoot + `\Capabilities`
	browserOpen = classes + linkID + `\shell\open\command`
)

func linkLine(exe string) string { return `"` + exe + `" --browse-open="%1"` }

// browserListed says whether this copy of Duskgrass is on Windows' list of browsers.
func browserListed() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, browserOpen, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, _ := k.GetStringValue("")
	return v == linkLine(ownExe())
}

// listBrowser writes this person's part of the registry only, or takes it out again.
func listBrowser(on bool) error {
	defer filesChanged()
	refused := errors.New("Windows did not allow that")
	if !on {
		if drop(appsList, browserName) != nil || dropKeys(browserOpen, classes+linkID+`\shell\open`, classes+linkID+`\shell`,
			classes+linkID+`\DefaultIcon`, classes+linkID, browserCan+`\URLAssociations`, browserCan, browserRoot) != nil {
			return refused
		}
		return nil
	}
	exe := ownExe()
	for _, k := range []struct {
		path   string
		values map[string]string
	}{
		{classes + linkID, map[string]string{"": "Web page", "URL Protocol": ""}},
		{classes + linkID + `\DefaultIcon`, map[string]string{"": `"` + exe + `",0`}},
		{browserOpen, map[string]string{"": linkLine(exe)}},
		{browserCan, map[string]string{"ApplicationName": browserName, "ApplicationDescription": "The browser inside Duskgrass"}},
		{browserCan + `\URLAssociations`, map[string]string{"http": linkID, "https": linkID}},
		{appsList, map[string]string{browserName: browserCan}},
	} {
		if write(k.path, k.values) != nil {
			return refused
		}
	}
	return nil
}

// chooseBrowser opens Windows' own page where the person picks the browser.
func chooseBrowser() error {
	return open("ms-settings:defaultapps?registeredAppUser=Duskgrass%20browser")
}
