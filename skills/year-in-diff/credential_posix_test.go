//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPrivateCredentialFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "credentials.json")
	if err := saveTokenFile(path, "linear", "fixture-token"); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("insecure credential file: %v %v", info, err)
	}
	if values, err := readSecretsAt(path); err != nil || values["linear"] != "fixture-token" {
		t.Fatalf("secure credential read failed: %v", err)
	}
	link := filepath.Join(dir, "link.json")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if _, err := readSecretsAt(link); err == nil {
		t.Fatal("accepted a credential symlink")
	}
	if err := saveTokenFile(link, "linear", "replacement"); err == nil {
		t.Fatal("replaced a credential symlink")
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := readSecretsAt(path); err == nil {
		t.Fatal("accepted an insecure credential file")
	}
}
