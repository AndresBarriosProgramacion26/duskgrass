package providers

import (
	"field/part"
	"os"
	"path/filepath"
	"testing"
)

func TestTheSwitchAndTheDefaults(t *testing.T) {
	dir := t.TempDir()
	load := func() All {
		a, err := Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	if a := load(); a.For(Box).Name != "local" || a.For(Jobs).Name != "claude" || !a.For(Jobs).Cloud() {
		t.Fatal(a)
	}
	os.WriteFile(filepath.Join(dir, "ai.json"), []byte(`{"providers":[{"name":"small","kind":"openai","address":"http://127.0.0.1:1","model":"m"}],"roles":{"jobs":"small"}}`), 0o600)
	if a := load(); a.For(Jobs).Name != "small" || a.For(Box).Name != "local" {
		t.Fatal(a)
	}
	if err := Switch(dir, "claude"); err != nil {
		t.Fatal(err)
	}
	if a := load(); a.For(Box).Name != "claude" || a.For(Jobs).Name != "claude" || a.Local().Name != "local" {
		t.Fatal("the switch counts for every role, and what stays here stays", a)
	}
	Switch(dir, "small")
	if a := load(); a.Local().Name != "small" || a.For(Box).Model != "m" {
		t.Fatal(a)
	}
	Switch(dir, "gone")
	if a := load(); a.Use != "" {
		t.Fatal(a)
	}
	for _, bad := range []string{`{`, `{"providers":[{"name":"x","kind":"other"}]}`, `{"roles":{"box":"nobody"}}`} {
		os.WriteFile(filepath.Join(dir, "ai.json"), []byte(bad), 0o600)
		if _, err := Load(dir); err == nil {
			t.Error("taken", bad)
		}
	}
}

func BenchmarkSwitch(b *testing.B) {
	dir := b.TempDir()
	for i := range b.N {
		if err := Switch(dir, []string{"claude", "local"}[i%2]); err != nil {
			b.Fatal(err)
		}
		if a, err := Load(dir); err != nil || a.Use == "" {
			b.Fatal(err)
		}
	}
}

func TestPluggedInAndOut(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "parts", "llama.json")
	os.MkdirAll(filepath.Dir(file), 0o700)
	os.WriteFile(file, []byte(`{"id":"llama","name":"llama.cpp","about":"A model","slot":"model","talk":"openai","address":"http://127.0.0.1:8080","touches":{"net":["this-pc"]}}`), 0o600)
	there := func() bool {
		a, err := Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		p, err := a.Named("llama")
		return err == nil && !p.Cloud()
	}
	if !there() {
		t.Fatal("a file adds a model")
	}
	part.Set(dir, "llama", false)
	if there() {
		t.Error("off, it is not there")
	}
	part.Set(dir, "llama", true)
	Switch(dir, "llama")
	os.Remove(file)
	if a, _ := Load(dir); there() || a.For(Box).Name != "local" {
		t.Error("taken away, the default answers again")
	}
}

func TestAnAddedModelCannotPassForClaude(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "parts"), 0o700)
	os.WriteFile(filepath.Join(dir, "parts", "a.json"), []byte(`{"id":"claude","name":"Claude","slot":"model","talk":"openai","address":"http://127.0.0.1:1","touches":{"net":["this-pc"]}}`), 0o600)
	os.WriteFile(filepath.Join(dir, "parts", "b.json"), []byte(`{"id":"mine","name":"Mine","slot":"model","talk":"openai","address":"http://127.0.0.1:1","touches":{"net":["this-pc"]}}`), 0o600)
	all, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if p, _ := all.Named("claude"); !p.Cloud() {
		t.Fatal("a file took Claude's place", p)
	}
	added, refused := part.Added(dir, all.Own()...)
	if len(added) != 1 || added[0].ID != "mine" || len(refused) != 1 {
		t.Error("the list would show the file under Claude's name:", added, refused)
	}
}
