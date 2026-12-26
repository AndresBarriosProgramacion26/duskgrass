package browse

import "testing"

func TestAddress(t *testing.T) {
	for in, want := range map[string]string{
		"example.com":            "https://example.com",
		" github.com/golang ":    "https://github.com/golang",
		"https://a.example/x?y":  "https://a.example/x?y",
		"best grass for shade":   Search + "best+grass+for+shade",
		"version 2.5":            Search + "version+2.5",
		"node.js":                "https://node.js",
		"3.14":                   Search + "3.14",
		"localhost:3000":         "http://localhost:3000",
		"192.168.1.1":            "http://192.168.1.1",
		"javascript:alert(1)":    Search + "javascript%3Aalert%281%29",
		"file:///c:/secret.txt":  Search + "file%3A%2F%2F%2Fc%3A%2Fsecret.txt",
		"user@mail.example.com ": Search + "user%40mail.example.com",
	} {
		if got := Address(in); got != want {
			t.Errorf("Address(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestWhereAnAIMayGo(t *testing.T) {
	for _, no := range []string{"http://127.0.0.1:5000/", "http://localhost/", "http://a.localhost/", "http://[::1]/", "http://192.168.1.1/",
		"http://10.0.0.2/", "http://169.254.169.254/", "http://router/", "http://nas.local/", "http://2130706433/", "http://127.1/",
		"http://0x7f.0x1/", "http://100.100.1.2/", "http://vps.tail1234.ts.net/", "http://localhost./", "file:///etc/passwd", "javascript:alert(1)", "data:text/html,x", "https://u:p@example.com/"} {
		if _, ok := web(no); ok {
			t.Errorf("%s was let through", no)
		}
	}
	for _, yes := range []string{"https://example.com/", "http://93.184.216.34/"} {
		if _, ok := web(yes); !ok {
			t.Errorf("%s was refused", yes)
		}
	}
}
