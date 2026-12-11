package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

var tokenVars = map[string]string{"github": "GITHUB_TOKEN", "jira": "JIRA_API_TOKEN", "linear": "LINEAR_API_KEY", "confluence": "CONFLUENCE_API_TOKEN", "notion": "NOTION_TOKEN"}

const keyService = "year-in-diff"

func command(input string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.WaitDelay = time.Second
	if input != "" {
		cmd.Stdin = strings.NewReader(input)
	} else {
		cmd.Stdin = bytes.NewReader(nil)
	}
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}
func clearClipboard(args []string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.WaitDelay = time.Second
	return cmd.Run()
}

func available(name string) bool { _, e := exec.LookPath(name); return e == nil }

func getToken(provider string) string {
	if provider == "github" && available("gh") {
		if saved, err := command("", "gh", "auth", "token", "--hostname", "github.com"); err == nil && saved != "" {
			return saved
		}
	}
	if value := strings.TrimSpace(os.Getenv(tokenVars[provider])); value != "" {
		return value
	}
	if value := readCredential(provider); value != "" {
		return value
	}
	values, err := readSecrets()
	if err != nil {
		return ""
	}
	return values[provider]
}

func baseDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".year-wrapped")
}

func readSecrets() (map[string]string, error) {
	root := baseDir()
	if root == "" {
		return nil, errors.New("could not locate the user home directory")
	}
	return readSecretsAt(filepath.Join(root, "credentials.json"))
}

func readSecretsAt(path string) (map[string]string, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil || !info.Mode().IsRegular() || !secureTokenFile(path, false) {
		return nil, errors.New("the credential file could not be read safely")
	}
	var values map[string]string
	if err = readJSON(path, &values); err != nil || values == nil {
		return nil, errors.New("the credential file could not be read safely")
	}
	return values, nil
}

func saveToken(provider, value string) (string, error) {
	if saveCredential(provider, value) {
		return "OS credential store", nil
	}
	root := baseDir()
	if root == "" {
		return "", errors.New("could not locate the user home directory")
	}
	path := filepath.Join(root, "credentials.json")
	return path, saveTokenFile(path, provider, value)
}

func saveTokenFile(path, provider, value string) error {
	values, err := readSecretsAt(path)
	if err != nil {
		return err
	}
	values[provider] = value
	root := filepath.Dir(path)
	if runtime.GOOS != "windows" {
		return writeJSON(path, values)
	}
	if err = os.MkdirAll(root, 0700); err != nil {
		return err
	}
	pending, err := os.MkdirTemp(root, ".credential-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(pending)
	// Restrict access before exposing even a temporary copy.
	f, err := os.Create(filepath.Join(pending, "credential.json"))
	if err != nil {
		return err
	}
	candidate := f.Name()
	if err = f.Close(); err != nil {
		return err
	}
	if !secureTokenFile(candidate, true) {
		return errors.New("could not restrict the credential file to your Windows account")
	}
	if err = writeRestrictedJSON(candidate, values); err != nil {
		return err
	}
	return os.Rename(candidate, path)
}

func providerSettings(name string) providerConfig {
	get := func(key string) string {
		return strings.TrimSpace(os.Getenv("YID_" + strings.ToUpper(name) + "_" + key))
	}
	return providerConfig{get("SITE"), get("EMAIL"), get("CLOUD_ID"), get("USER_ID")}
}
func authorization(name, secret string, c providerConfig) (map[string]string, error) {
	h := map[string]string{"Authorization": "Bearer " + secret}
	switch name {
	case "jira", "confluence":
		if c.email == "" {
			return nil, fmt.Errorf("set YID_%s_EMAIL for Atlassian authentication", strings.ToUpper(name))
		}
		h["Authorization"] = "Basic " + base64.StdEncoding.EncodeToString([]byte(c.email+":"+secret))
	case "linear":
		if strings.HasPrefix(secret, "lin_api_") {
			h["Authorization"] = secret
		}
	case "notion":
		h["Notion-Version"] = notionVersion
	}
	return h, nil
}

var tokenShape = map[string]*regexp.Regexp{
	"github":     regexp.MustCompile(`^(gh[pousr]_|github_pat_)[A-Za-z0-9_]{20,}$`),
	"jira":       regexp.MustCompile(`^ATATT[A-Za-z0-9_.=-]{20,}$`),
	"confluence": regexp.MustCompile(`^ATATT[A-Za-z0-9_.=-]{20,}$`),
	"linear":     regexp.MustCompile(`^lin_api_[A-Za-z0-9_]{24,}$`),
	"notion":     regexp.MustCompile(`^(ntn_|secret_)[A-Za-z0-9_]{24,}$`),
}

func clipboardLogin(provider string, read func() (string, error), validate func(string) error, save func(string) (string, error), clear func() error) (string, error) {
	pattern := tokenShape[provider]
	if pattern == nil {
		return "", errors.New("choose github, jira, linear, confluence, or notion")
	}
	value, err := read()
	if err != nil {
		return "", errors.New("could not read the clipboard")
	}
	value = strings.TrimSpace(value)
	if !pattern.MatchString(value) {
		return "", errors.New("no matching provider token found; clipboard was left intact")
	}
	if err = validate(value); err != nil {
		return "", err
	}
	location, err := save(value)
	if err != nil {
		return "", err
	}
	if current, e := read(); e == nil && strings.TrimSpace(current) == value {
		if e = clear(); e != nil {
			return location, errors.New("token was stored; clear the clipboard manually")
		}
	}
	return location, nil
}

func clipboardCommands() ([]string, []string, error) {
	switch runtime.GOOS {
	case "darwin":
		return []string{"pbpaste"}, []string{"pbcopy"}, nil
	case "windows":
		return []string{"powershell.exe", "-NoProfile", "-NonInteractive", "-Command", "[Console]::OutputEncoding=[Text.Encoding]::UTF8; Get-Clipboard -Raw"},
			[]string{"powershell.exe", "-NoProfile", "-NonInteractive", "-STA", "-Command", "$ErrorActionPreference='Stop'; Add-Type -AssemblyName System.Windows.Forms; [System.Windows.Forms.Clipboard]::Clear()"}, nil
	default:
		if available("wl-paste") && available("wl-copy") {
			return []string{"wl-paste", "--no-newline"}, []string{"wl-copy", "--clear"}, nil
		}
		if available("xclip") {
			return []string{"xclip", "-selection", "clipboard", "-out"}, []string{"xclip", "-selection", "clipboard", "-in"}, nil
		}
		if available("xsel") {
			return []string{"xsel", "--clipboard", "--output"}, []string{"xsel", "--clipboard", "--clear"}, nil
		}
	}
	return nil, nil, errors.New("use a clipboard CLI or configure the token as an environment variable")
}
