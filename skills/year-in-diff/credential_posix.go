//go:build !windows

package main

import (
	"fmt"
	"os"
	"regexp"
	"runtime"
)

func readCredential(provider string) string {
	var value string
	switch {
	case runtime.GOOS == "darwin":
		value, _ = command("", "security", "find-generic-password", "-s", keyService, "-a", provider, "-w")
	case available("secret-tool"):
		value, _ = command("", "secret-tool", "lookup", "service", keyService, "provider", provider)
	}
	return value
}

var safeKeychainToken = regexp.MustCompile(`^[A-Za-z0-9_.=-]+$`)

func saveCredential(provider, value string) bool {
	switch {
	case runtime.GOOS == "darwin" && safeKeychainToken.MatchString(value):
		input := fmt.Sprintf("add-generic-password -U -s %q -a %q -w %q\nquit\n", keyService, provider, value)
		_, err := command(input, "security", "-i")
		return err == nil && readCredential(provider) == value
	case runtime.GOOS != "darwin" && available("secret-tool"):
		_, err := command(value, "secret-tool", "store", "--label="+keyService+" "+provider, "service", keyService, "provider", provider)
		return err == nil
	}
	return false
}

func secureTokenFile(path string, _ bool) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().Perm()&0077 == 0
}
