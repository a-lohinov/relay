package main

import (
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestLinkedFolder(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a b", "file"), "")
	folder := filepath.Join(dir, "a b")
	for link, want := range map[string]string{
		"relay://open?path=" + url.QueryEscape(folder):                            folder,
		"relay://open?path=" + url.QueryEscape(folder+"/file"):                    folder,
		"relay://open?path=" + url.QueryEscape(folder+"/../a b/") + "&command=ls": folder,
		"relay://open?path=" + url.QueryEscape(folder+"/none"):                    "",
		"relay://open?path=a": "",
		"relay://open":        "",
		"relay://run?path=" + url.QueryEscape(folder): "",
	} {
		if got, err := linkedFolder(link); got != want || (err == nil) != (want != "") {
			t.Errorf("%s opens %q, %v", link, got, err)
		}
	}
}

// The script gives the system a link to the very folder, whatever its name.
func TestCommandScript(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(dir, "it's 100% ünï & \"q\" 界 [a]*?\n+#")
	write(t, filepath.Join(folder, "file"), "")
	at := filepath.Join(dir, "relay")
	// open would start Relay: the test has the link instead.
	script := strings.Replace(string(commandFile()), "exec /usr/bin/open", "print -rn --", 1)
	write(t, at, script)
	run := func(args ...string) (string, error) {
		c := exec.Command("/bin/zsh", append([]string{"-f", at}, args...)...)
		c.Dir = folder
		out, err := c.Output()
		return string(out), err
	}
	for _, args := range [][]string{nil, {"."}, {"file"}, {folder}, {"--", "../" + filepath.Base(folder)}} {
		link, err := run(args...)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := linkedFolder(link); got != folder {
			t.Errorf("%q opens %q, %v", args, got, err)
		}
	}
	for _, args := range [][]string{{"none"}, {"-x"}, {".", "."}} {
		if out, err := run(args...); err == nil || out != "" {
			t.Errorf("%q gives %q", args, out)
		}
	}
}

func TestInstallIn(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	bin := filepath.Join(home, ".local/bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	path := []string{"/usr/bin", bin}
	for range 2 { // the second over the first
		at, err := installIn(path, commandFile())
		if err != nil || at != filepath.Join(bin, commandName()) {
			t.Fatalf("installed at %q, %v", at, err)
		}
		if info, err := os.Stat(at); err != nil || info.Mode().Perm() != 0o755 {
			t.Errorf("the mode is %v, %v", info.Mode(), err)
		}
	}
	other := filepath.Join(bin, commandName())
	write(t, other, "another's")
	if _, err := installIn(path, commandFile()); err == nil {
		t.Error("replaced another program")
	}
	if data, _ := os.ReadFile(other); string(data) != "another's" {
		t.Error("changed another program")
	}
}
