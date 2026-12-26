package wlan

import (
	"encoding/xml"
	"strings"
	"testing"
)

func TestProfile(t *testing.T) {
	p, err := Profile([]byte(`Shop & "Café"`), WPA2, `a<b>&"c'12</keyMaterial>`)
	var v struct {
		Name string `xml:"name"`
		Hex  string `xml:"SSIDConfig>SSID>hex"`
		Auth string `xml:"MSM>security>authEncryption>authentication"`
		Key  string `xml:"MSM>security>sharedKey>keyMaterial"`
	}
	if err != nil || xml.Unmarshal([]byte(p), &v) != nil || v.Name != `Shop & "Café"` || v.Key != `a<b>&"c'12</keyMaterial>` || v.Auth != "WPA2PSK" || !strings.HasPrefix(v.Hex, "53686F70") {
		t.Errorf("%v %+v %s", err, v, p)
	}
	if p, err := Profile([]byte("x"), Open, ""); err != nil || strings.Contains(p, "sharedKey") {
		t.Error(err, p)
	}
	for _, bad := range []struct {
		ssid string
		auth uint32
		pw   string
	}{{"", Open, ""}, {strings.Repeat("x", 33), Open, ""}, {"x", WPA2, "short"}, {"x", WPA2, strings.Repeat("x", 64)}, {"x", WPA3, ""}, {"x", 6, "12345678"}, {"x", WPA2, "1234567\n8"}} {
		if _, err := Profile([]byte(bad.ssid), bad.auth, bad.pw); err == nil {
			t.Errorf("%+v", bad)
		}
	}
}
