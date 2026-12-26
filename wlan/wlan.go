// Package wlan writes what Windows needs to know to join a Wi-Fi network for the first time.
package wlan

import (
	"bytes"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"strings"
	"unicode/utf8"
)

// How a network is protected, as Windows counts them.
const (
	Open = 1
	WPA2 = 7
	WPA3 = 9
)

// Can is true for the kinds that need nothing more than a password. Offices and universities ask for more.
func Can(auth uint32) bool { return auth == Open || auth == WPA2 || auth == WPA3 }

// Name is how a network calls itself. It can hold any bytes.
func Name(ssid []byte) string { return strings.ToValidUTF8(string(ssid), "�") }

// Profile is the note Windows keeps about a network. The password is in it, so it goes to Windows and nowhere else.
func Profile(ssid []byte, auth uint32, password string) (string, error) {
	if len(ssid) == 0 || len(ssid) > 32 || !Can(auth) {
		return "", errors.New("This kind of network can't be joined from here")
	}
	for _, r := range password {
		if r < 32 || r == 127 || r == utf8.RuneError {
			return "", errors.New("The password has a letter in it that can't be right")
		}
	}
	if auth == WPA2 && (len(password) < 8 || len(password) > 63) {
		return "", errors.New("The password has 8 to 63 letters")
	}
	if auth == WPA3 && (password == "" || len(password) > 127) {
		return "", errors.New("Type the password first")
	}
	text := func(s string) string { var b bytes.Buffer; xml.EscapeText(&b, []byte(s)); return b.String() }
	how, key := "<authentication>open</authentication><encryption>none</encryption>", ""
	if auth != Open {
		how = "<authentication>" + map[uint32]string{WPA2: "WPA2PSK", WPA3: "WPA3SAE"}[auth] + "</authentication><encryption>AES</encryption>"
		key = "<sharedKey><keyType>passPhrase</keyType><protected>false</protected><keyMaterial>" + text(password) + "</keyMaterial></sharedKey>"
	}
	name := text(Name(ssid))
	return `<?xml version="1.0"?><WLANProfile xmlns="http://www.microsoft.com/networking/WLAN/profile/v1"><name>` + name + "</name><SSIDConfig><SSID><hex>" + strings.ToUpper(hex.EncodeToString(ssid)) + "</hex><name>" + name +
		"</name></SSID></SSIDConfig><connectionType>ESS</connectionType><connectionMode>auto</connectionMode><MSM><security><authEncryption>" + how + "<useOneX>false</useOneX></authEncryption>" + key + "</security></MSM></WLANProfile>", nil
}
