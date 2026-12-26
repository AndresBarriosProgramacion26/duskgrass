package clip

import (
	"strings"
	"testing"
	"time"
)

func TestList(t *testing.T) {
	var c List
	now := time.Now()
	c.Add("before it is on", now)
	c.Switch(true)
	for _, s := range []string{"one", " ", "two", "one", strings.Repeat("x", longest+1)} {
		c.Add(s, now)
	}
	l := c.Items(now)
	if len(l) != 2 || l[0].Text != "one" || l[1].Text != "two" {
		t.Fatalf("%+v", l)
	}
	if s, ok := c.Text(l[1].ID); !ok || s != "two" {
		t.Fatal(s, ok)
	}
	c.Forget(l[0].ID)
	if _, ok := c.Text(l[0].ID); ok || len(c.Items(now)) != 1 {
		t.Fatal("not forgotten")
	}
	long := "  " + strings.Repeat("ල", 400)
	c.Add(long, now)
	if i := c.Items(now)[0]; !i.More || len([]rune(i.Text)) != shown {
		t.Fatal(i.More, len(i.Text))
	}
	if s, _ := c.Text(c.Items(now)[0].ID); s != long {
		t.Fatal("the whole text comes back as it was")
	}
	if len(c.Items(now.Add(keep+time.Second))) != 0 {
		t.Fatal("kept too long")
	}
	c.Add("again", now)
	c.Switch(false)
	c.Switch(true)
	if len(c.Items(now)) != 0 {
		t.Fatal("off must forget")
	}
}

func TestRoom(t *testing.T) {
	var c List
	c.Switch(true)
	now := time.Now()
	for i := range most + 20 {
		c.Add(strings.Repeat("a", i+1), now)
	}
	if n := len(c.Items(now)); n != most {
		t.Fatal(n)
	}
	for i := range 40 {
		c.Add(strings.Repeat("b", longest-i), now)
	}
	size := 0
	for _, i := range c.Items(now) {
		s, _ := c.Text(i.ID)
		size += len(s)
	}
	if size > room || size < room/2 {
		t.Fatal(size)
	}
}

func TestSecret(t *testing.T) {
	for _, s := range []string{"Tr0ub4dor&3", "xK9#mQ2$vL", "sk-abc123DEF456ghi", "hunter2hunter2!", "AKIA4EXAMPLE7KEYabc", "P@ssw0rd.2026!"} {
		if !Secret(s) {
			t.Error("missed:", s)
		}
	}
	for _, s := range []string{"hello world", "https://example.com/Watch?v=A1b2C3", `C:\Users\Example\File1.txt`, "Report-2026.xlsx", "someone1@example.com", "12345678901", "077-123-4567", "Duskgrass", "/home/user/Thing1", "www.Example1.com", "short1A"} {
		if Secret(s) {
			t.Error("taken for a password:", s)
		}
	}
	var c List
	c.Switch(true)
	now := time.Now()
	c.Add("xK9#mQ2$vL", now)
	if i := c.Items(now)[0]; !i.Secret || i.Text != "" {
		t.Fatalf("%+v", i)
	}
	c.Tidy(now.Add(keepSecret + time.Second))
	if len(c.l) != 0 {
		t.Fatal("still in memory")
	}
}
