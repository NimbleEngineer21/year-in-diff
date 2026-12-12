# Source setup

Use the executable for your platform and the providers’ read permissions. Demo mode works offline.

| Provider | Credentials and scope |
| --- | --- |
| GitHub code | A signed-in `gh` for github.com or `GITHUB_TOKEN`. Grant access to the repositories you want covered. Commits come from default branches of repositories visible in the contribution index. GitHub's PR search determines visible PRs and review candidates. |
| GitHub Issues | Same credential. Set `YID_GITHUB_ISSUES=1` or request `--sources github-issues`. Counts visible authored or currently assigned issues. |
| Jira Cloud | `JIRA_API_TOKEN`, `YID_JIRA_EMAIL`, and `YID_JIRA_SITE` such as `https://team.atlassian.net`. For a scoped token, set `YID_JIRA_CLOUD_ID` instead of the site. Counts visible reported or currently assigned issues. |
| Linear | `LINEAR_API_KEY` from your own account. Counts visible issues you created or are currently assigned. |
| Confluence Cloud | `CONFLUENCE_API_TOKEN`, `YID_CONFLUENCE_EMAIL`, and `YID_CONFLUENCE_SITE`. For a scoped token, set `YID_CONFLUENCE_CLOUD_ID` instead of the site. Counts pages created by the viewer or with the viewer as the latest editor. |
| Notion | `NOTION_TOKEN` from a connection with read access to the pages you want covered, or a personal access token. Workspace-owned connections also require `YID_NOTION_USER_ID` set to your own human user ID. Counts created or most-recently-edited pages visible to the token. |

Create a token in the provider UI. Copy it and run, for example,
`year-in-diff login linear`. The command checks the token shape, makes one
identity API call, writes the validated token, then clears it from the clipboard
if it is still there. On Linux, clipboard login uses wl-clipboard, xclip, or
xsel when available. Environment credentials also work on headless machines
and can use token formats outside the clipboard detector's patterns.

GitHub reads `gh auth token` first, then `GITHUB_TOKEN`. Other providers start
with their environment variable. The next fallback is macOS Keychain, Linux
Secret Service (`secret-tool`), or Windows Credential Manager. The last fallback
is `~/.year-wrapped/credentials.json` with owner-only permissions (0600 on POSIX,
an account-only ACL on Windows).

## Modes and local files

- **Full** connects GitHub code and at least one tracker or docs source.
- **Code-only** connects GitHub code.
- **Tracker-only** connects tracker or docs sources. This includes docs-only use.
- **Demo** uses synthetic data. The demo writes its summary beside the deck.

A live run puts `summary.json` and the GitHub response cache under
`~/.year-wrapped/<year>/`. The command prints the precise paths and a deletion
command. `--no-cache` skips raw-response persistence. The deck and ASCII exports
go to the working directory or `--output-dir`. Delete those exports separately
if desired. The share card uses aggregate counts. Review a personal summary
before pasting it into a chatbot and review any PNG before posting it.

Live dates use the operating system's time zone by default, including daylight
saving changes. Pass an IANA timezone with `--timezone`. The executable includes the timezone database. `--chronotype` adds a private
local-hour histogram. `--labels` includes visible repository and project
labels. `--org LOGIN` in full mode queries accessible org membership and PRs,
computes the viewer's percentile in memory, and retains only that percentile.
Exports contain no credentials.

GitHub totals include visible personal repositories and every organization
accessible to the active GitHub credential. Repository identity includes its
owner, so two organizations can each have a repository called `tools`.
`--org LOGIN` applies only to that run's percentile. Each tracker or docs
adapter connects to one configured account, site, or workspace per run.

GitHub search uses weekly windows and four workers. An open result expires
within 12 hours and is refreshed when its window closes. A closed window
stays fresh until 14 days after close. Historical windows first fetched after
that interval get a 14-day refresh cycle. The Go collector uses new cache
keys. If you want to remove old Python cache entries, delete that year's
`cache/` folder after collection finishes. This leaves the saved summary intact.

The collector respects provider retry and rate-limit reset times within its
time budget. Provider size, throttling, token visibility, and indexing can
limit coverage. A Confluence page with missing creator information counts
when its recorded latest editor is the viewer.

## Repository history

GitHub's creation contributions identify repositories created by the viewer.
Dated archives cover non-fork repositories the viewer currently owns. A quiet
repository is a personal repository that had visible work from the viewer
last year and has none this year. Repositories already archived by the end
of the recap are excluded from the quiet count. That count requires a
complete archive lookup. Current-year recaps reflect year-to-date activity.

Outside-repository cards count the viewer's opened PRs, submitted reviews,
and authored commits outside their personal namespace, including work in
organizations they own. The licensed-public subset uses GitHub's detected
license and public visibility. The organization card requires prior-year
organization activity and compares stable organization IDs across two years.
It covers the fetched PRs, reviews, and authored default-branch commits.
It does not report membership or activity outside those records.

Review paths count the viewer's PRs opened in the reporting year and review
records submitted before the end of that year. The direct-push card counts
only activity GitHub returned for the viewer on the current default branch of
repositories discovered from their work. Repository permissions, API coverage,
and the live run's time budget can limit the count.
