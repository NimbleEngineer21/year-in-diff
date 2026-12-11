"""Validate a clipboard token with one provider request, then store it."""

import argparse
import re
import shutil
import sys

from adapters import confluence, github, jira, linear, notion
from core import ApiError, Client
from credentials import TOKEN_VARS, command, headers, settings, store_token

PATTERNS = {
    "github": r"(?:gh[pousr]_|github_pat_)[A-Za-z0-9_]{20,}",
    "jira": r"ATATT[A-Za-z0-9_.=-]{20,}",
    "confluence": r"ATATT[A-Za-z0-9_.=-]{20,}",
    "linear": r"lin_api_[A-Za-z0-9_]{24,}",
    "notion": r"(?:ntn_|secret_)[A-Za-z0-9_]{24,}",
}


def clipboard_login(provider, read, clear, validate, save):
    token = read().strip()
    if not re.fullmatch(PATTERNS[provider], token) or not validate(token):
        return False
    save(token)
    if read().strip() == token:
        clear()
    return True


def clipboard():
    if sys.platform == "darwin":
        return ["pbpaste"], ["pbcopy"], ""
    if sys.platform == "win32":
        powershell = ["powershell.exe", "-NoProfile", "-NonInteractive", "-Command"]
        return (powershell + ["[Console]::OutputEncoding=[Text.Encoding]::UTF8; Get-Clipboard -Raw"],
                ["powershell.exe", "-NoProfile", "-NonInteractive", "-STA", "-Command",
                 "$ErrorActionPreference='Stop'; Add-Type -AssemblyName System.Windows.Forms; "
                 "[System.Windows.Forms.Clipboard]::Clear()"], "")
    if shutil.which("wl-paste") and shutil.which("wl-copy"):
        return ["wl-paste", "--no-newline"], ["wl-copy", "--clear"], ""
    if shutil.which("xclip"):
        return ["xclip", "-selection", "clipboard", "-out"], ["xclip", "-selection", "clipboard", "-in"], ""
    if shutil.which("xsel"):
        return ["xsel", "--clipboard", "--output"], ["xsel", "--clipboard", "--clear"], ""
    raise RuntimeError("Install a clipboard CLI or configure the token as an environment variable.")


def validate(provider, secret):
    config = settings(provider)
    # Login makes one request. It neither retries nor sends the token anywhere else.
    class OneRequest(Client):
        def request(self, url, **kwargs):
            return super().request(url, **{**kwargs, "attempts": 1})

    probe = OneRequest(headers(provider, secret, config))
    if provider == "github":
        return bool(probe.graphql(github.URL, github.VIEWER)["viewer"])
    if provider == "jira":
        return bool(jira.identify(probe, config))
    if provider == "confluence":
        return bool(confluence.identify(probe, config))
    if provider == "linear":
        return bool(linear.identify(probe))
    return bool(notion.identify(probe).get("id"))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("provider", choices=TOKEN_VARS)
    args = parser.parse_args()

    def read():
        result = command(read_command)
        if not result or result.returncode:
            raise RuntimeError("Could not read the clipboard.")
        return result.stdout

    def clear():
        result = command(clear_command, empty)
        if result is None or result.returncode:
            print("The token was stored. Clear the clipboard manually.", file=sys.stderr)

    try:
        read_command, clear_command, empty = clipboard()
        stored = clipboard_login(args.provider, read, clear, lambda secret: validate(args.provider, secret),
                                 lambda secret: print("Stored in " + store_token(args.provider, secret)))
        if not stored:
            parser.exit(1, "Could not validate a matching provider token. The clipboard was left intact.\n")
    except (ApiError, KeyError, ValueError, OSError, RuntimeError) as exc:
        parser.exit(1, f"Login did not finish: {exc}\n")


if __name__ == "__main__":
    main()
