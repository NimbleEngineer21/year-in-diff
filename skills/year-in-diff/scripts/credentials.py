"""Environment, OS credential store, and private file access."""

import base64
import ctypes
import json
import os
import re
import shutil
import stat
import subprocess
import sys
import tempfile
from ctypes import wintypes
from pathlib import Path

from core import DATA_HOME, write_json

TOKEN_VARS = {"github": "GITHUB_TOKEN", "jira": "JIRA_API_TOKEN", "linear": "LINEAR_API_KEY",
              "confluence": "CONFLUENCE_API_TOKEN", "notion": "NOTION_TOKEN"}
SERVICE = "year-in-diff"
CONFIG = DATA_HOME / "credentials.json"


def command(args, input_text=None):
    try:
        return subprocess.run(args, input=input_text, text=True, capture_output=True, timeout=8,
                              check=False, encoding="utf-8")
    except (OSError, ValueError, subprocess.TimeoutExpired):
        return None


def windows_credential(provider, value=None):
    """Use Credential Manager's native API so the token never enters cmdkey argv."""
    class Credential(ctypes.Structure):
        _fields_ = [
            ("Flags", wintypes.DWORD), ("Type", wintypes.DWORD), ("TargetName", wintypes.LPWSTR),
            ("Comment", wintypes.LPWSTR), ("LastWritten", wintypes.FILETIME),
            ("CredentialBlobSize", wintypes.DWORD), ("CredentialBlob", ctypes.POINTER(ctypes.c_ubyte)),
            ("Persist", wintypes.DWORD), ("AttributeCount", wintypes.DWORD),
            ("Attributes", ctypes.c_void_p), ("TargetAlias", wintypes.LPWSTR),
            ("UserName", wintypes.LPWSTR),
        ]

    api = ctypes.WinDLL("Advapi32", use_last_error=True)
    target = f"{SERVICE}/{provider}"
    generic, local = 1, 2
    if value is None:
        pointer = ctypes.POINTER(Credential)()
        api.CredReadW.argtypes = [wintypes.LPCWSTR, wintypes.DWORD, wintypes.DWORD,
                                  ctypes.POINTER(ctypes.POINTER(Credential))]
        api.CredReadW.restype = wintypes.BOOL
        api.CredFree.argtypes = [ctypes.c_void_p]
        api.CredFree.restype = None
        if not api.CredReadW(target, generic, 0, ctypes.byref(pointer)):
            return None
        try:
            return ctypes.string_at(pointer.contents.CredentialBlob,
                                    pointer.contents.CredentialBlobSize).decode("utf-8")
        finally:
            api.CredFree(pointer)
    data = value.encode("utf-8")
    blob = (ctypes.c_ubyte * len(data)).from_buffer_copy(data)
    credential = Credential(Type=generic, TargetName=target, CredentialBlobSize=len(data),
                            CredentialBlob=blob, Persist=local, UserName=provider)
    api.CredWriteW.argtypes = [ctypes.POINTER(Credential), wintypes.DWORD]
    api.CredWriteW.restype = wintypes.BOOL
    return bool(api.CredWriteW(ctypes.byref(credential), 0))


def keychain(provider, value=None):
    if sys.platform == "win32":
        try:
            return windows_credential(provider, value)
        except (OSError, UnicodeError):
            return None
    if sys.platform == "darwin":
        if value is None:
            result = command(["security", "find-generic-password", "-s", SERVICE, "-a", provider, "-w"])
        else:
            # security's interactive input can take a quoted -w without exposing it in ps.
            if not re.fullmatch(r"[A-Za-z0-9_.=-]+", value):
                return None
            instructions = f'add-generic-password -U -s "{SERVICE}" -a "{provider}" -w "{value}"\nquit\n'
            result = command(["security", "-i"], instructions)
            return bool(result and result.returncode == 0 and keychain(provider) == value)
    elif shutil.which("secret-tool"):
        args = ["secret-tool"]
        if value is None:
            result = command(args + ["lookup", "service", SERVICE, "provider", provider])
        else:
            result = command(args + ["store", f"--label={SERVICE} {provider}", "service", SERVICE,
                                     "provider", provider], value)
    else:
        return None
    if not result or result.returncode:
        return None
    return result.stdout.strip() if value is None else True


def read_config(strict=False):
    try:
        if CONFIG.is_symlink() or (os.name != "nt" and stat.S_IMODE(CONFIG.stat().st_mode) & 0o077):
            raise OSError("Insecure credential file.")
        if os.name == "nt" and CONFIG.exists() and not secure_windows_file(CONFIG):
            raise OSError("Insecure credential file.")
        with CONFIG.open(encoding="utf-8") as file:
            value = json.load(file)
        if not isinstance(value, dict):
            raise ValueError("Invalid credential file.")
        return value
    except FileNotFoundError:
        return {}
    except (OSError, ValueError):
        if strict:
            raise OSError("The credential file exists but could not be read safely.") from None
        return {}


def secure_windows_file(path, enforce=False):
    script = (
        "$ErrorActionPreference='Stop'; [Console]::InputEncoding=[Text.Encoding]::UTF8; "
        "$p=[Console]::In.ReadLine(); "
        "$owner=[Security.Principal.WindowsIdentity]::GetCurrent().User; "
    )
    if enforce:
        script += (
            "$acl=New-Object Security.AccessControl.FileSecurity; $acl.SetOwner($owner); "
            "$acl.SetAccessRuleProtection($true,$false); "
            "$rule=New-Object Security.AccessControl.FileSystemAccessRule($owner,'FullControl','Allow'); "
            "$acl.AddAccessRule($rule); Set-Acl -LiteralPath $p -AclObject $acl"
        )
    else:
        script += (
            "$acl=Get-Acl -LiteralPath $p; $sid=[Security.Principal.SecurityIdentifier]; "
            "if (!$acl.AreAccessRulesProtected -or $acl.GetOwner($sid) -ne $owner) { exit 1 }; "
            "foreach ($rule in $acl.GetAccessRules($true,$true,$sid)) { "
            "if ($rule.AccessControlType -eq 'Allow' -and $rule.IdentityReference -ne $owner) { exit 1 } }"
        )
    result = command(["powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script],
                     str(path) + "\n")
    return bool(result and result.returncode == 0)


def store_token(provider, value):
    if keychain(provider, value):
        return "OS credential store"
    config = read_config(strict=True)
    config[provider] = value
    if os.name == "nt":
        CONFIG.parent.mkdir(parents=True, exist_ok=True)
        fd, name = tempfile.mkstemp(dir=CONFIG.parent)
        os.close(fd)
        pending = Path(name)
        try:
            if not secure_windows_file(pending, enforce=True):
                raise OSError("Could not restrict the credential file to your Windows account.")
            with pending.open("w", encoding="utf-8") as file:
                json.dump(config, file, indent=2)
            pending.replace(CONFIG)
        finally:
            pending.unlink(missing_ok=True)
    else:
        write_json(CONFIG, config)
    return str(CONFIG)


def token(provider):
    if provider == "github" and shutil.which("gh"):
        auth = command(["gh", "auth", "token", "--hostname", "github.com"])
        if auth and not auth.returncode and auth.stdout.strip():
            return auth.stdout.strip()
    stored = os.environ.get(TOKEN_VARS[provider]) or keychain(provider) or read_config().get(provider)
    return stored if isinstance(stored, str) else None


def settings(provider):
    prefix = "YID_" + provider.upper() + "_"
    return {key: os.environ[prefix + key.upper()].strip() for key in ("site", "email", "cloud_id", "user_id")
            if os.environ.get(prefix + key.upper(), "").strip()}


def headers(provider, secret, config):
    if provider in {"jira", "confluence"}:
        email = config.get("email")
        if not email:
            raise ValueError(f"Set YID_{provider.upper()}_EMAIL for Atlassian API authentication.")
        value = base64.b64encode(f"{email}:{secret}".encode()).decode("ascii")
        return {"Authorization": f"Basic {value}"}
    if provider == "notion":
        from adapters.notion import VERSION
        return {"Authorization": f"Bearer {secret}", "Notion-Version": VERSION}
    if provider == "linear" and secret.startswith("lin_api_"):
        return {"Authorization": secret}
    return {"Authorization": f"Bearer {secret}"}
