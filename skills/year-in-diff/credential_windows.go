package main

import (
	"runtime"
	"syscall"
	"unsafe"
)

type winCredential struct {
	flags, kind     uint32
	target, comment *uint16
	written         syscall.Filetime
	size            uint32
	blob            *byte
	persist, count  uint32
	attributes      uintptr
	alias, user     *uint16
}

var advapi = syscall.NewLazyDLL("advapi32.dll")
var credRead = advapi.NewProc("CredReadW")
var credWrite = advapi.NewProc("CredWriteW")
var credFree = advapi.NewProc("CredFree")

func readCredential(provider string) string {
	target, _ := syscall.UTF16PtrFromString(keyService + "/" + provider)
	var c *winCredential
	ok, _, _ := credRead.Call(uintptr(unsafe.Pointer(target)), 1, 0, uintptr(unsafe.Pointer(&c)))
	runtime.KeepAlive(target)
	if ok == 0 || c == nil {
		return ""
	}
	defer credFree.Call(uintptr(unsafe.Pointer(c)))
	if c.blob == nil || c.size > 65536 {
		return ""
	}
	return string(unsafe.Slice(c.blob, c.size))
}

func saveCredential(provider, value string) bool {
	if value == "" {
		return false
	}
	target, _ := syscall.UTF16PtrFromString(keyService + "/" + provider)
	user, _ := syscall.UTF16PtrFromString(provider)
	raw := []byte(value)
	c := winCredential{kind: 1, target: target, size: uint32(len(raw)), blob: &raw[0], persist: 2, user: user}
	ok, _, _ := credWrite.Call(uintptr(unsafe.Pointer(&c)), 0)
	runtime.KeepAlive(c)
	return ok != 0
}

func secureTokenFile(path string, enforce bool) bool {
	script := "$ErrorActionPreference='Stop'; [Console]::InputEncoding=[Text.Encoding]::UTF8; " +
		"$p=[Console]::In.ReadLine(); $owner=[Security.Principal.WindowsIdentity]::GetCurrent().User; "
	if enforce {
		script += "$acl=New-Object Security.AccessControl.FileSecurity; $acl.SetOwner($owner); " +
			"$acl.SetAccessRuleProtection($true,$false); " +
			"$rule=New-Object Security.AccessControl.FileSystemAccessRule($owner,'FullControl','Allow'); " +
			"$acl.AddAccessRule($rule); Set-Acl -LiteralPath $p -AclObject $acl"
	} else {
		script += "$acl=Get-Acl -LiteralPath $p; $sid=[Security.Principal.SecurityIdentifier]; " +
			"if (!$acl.AreAccessRulesProtected -or $acl.GetOwner($sid) -ne $owner) { exit 1 }; " +
			"foreach ($rule in $acl.GetAccessRules($true,$true,$sid)) { " +
			"if ($rule.AccessControlType -eq 'Allow' -and $rule.IdentityReference -ne $owner) { exit 1 } }"
	}
	_, err := command(path+"\n", "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
	return err == nil
}
