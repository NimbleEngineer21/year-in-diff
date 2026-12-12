# Year-End Diff

**Your engineering year, one card at a time.**

Turn a year of pull requests, reviews, tickets, and docs into a personal deck.
Play it in your browser, revisit it in your terminal, or share a portrait PNG.

[![CI](https://github.com/NimbleEngineer21/year-in-diff/actions/workflows/ci.yml/badge.svg)](https://github.com/NimbleEngineer21/year-in-diff/actions/workflows/ci.yml)
[![MIT license](https://img.shields.io/badge/license-MIT-5942d2)](LICENSE)
[![Go](https://img.shields.io/badge/built%20with-Go-00ADD8)](#try-the-demo)

<p align="center">
  <img src="docs/demo.gif" alt="Animated Year in Diff demo with a portrait cover, yearly totals, review activity, a quiz, and the share card" width="420">
</p>

<p align="center"><em>Made with the built-in synthetic dataset.</em></p>

## Play your public recap

[Open Year-End Diff on GitHub Pages](https://nimbleengineer21.github.io/year-in-diff/).
Enter a GitHub username and choose **Make my recap**. Step through the cards
with the arrows or tap the deck. **Share link** opens on the final recap when a
recipient visits, with **Replay recap** for the whole story and **Make yours**
to start their own. Slack and Discord can show a branded preview of the link.
**Download PNG** saves the current card.

Choose **Find a review duet** to look for a teammate you exchanged public PR
reviews with. The lookup uses a bounded sample of public reviews from the
recap year. When it finds a two-way exchange, the deck adds a card and
**Share link** includes the duet.

Build the standalone site from a checkout to run it locally.

```sh
go -C skills/year-in-diff run . web-demo --output ../../dist/index.html
```

The browser reads public pull request activity directly from GitHub. The public
page is ad-free and works without GitHub sign-in, an API key, or a model.
Public searches use GitHub's anonymous API limits. If GitHub returns partial
results, the deck labels them and omits unavailable metrics. The repository,
monthly activity, and comeback cards use up to 50 recent public PR openings
from the reporting year. The calendar follows UTC.

You can also open the generated file offline and choose **Start demo** to play
the synthetic deck. At the end, choose **Show me more** to open cards skipped
in the highlights, or **Replay highlights** to start over.

### Try the command-line demo

1. Download the ZIP for your platform from the [latest release](https://github.com/NimbleEngineer21/year-in-diff/releases/latest). Choose `arm64` for Apple Silicon or ARM64 systems, and `amd64` for Intel or AMD x64 systems.
2. Extract the ZIP and open a terminal in the folder containing the extracted `year-in-diff` directory.
3. Run the command for your platform.

macOS and Linux

```sh
./year-in-diff/bin/year-in-diff demo
```

Windows PowerShell

```powershell
.\year-in-diff\bin\year-in-diff.exe demo
```

Open `year-in-diff-demo.html` from that folder in Finder, File Explorer, or your
file manager. The demo uses synthetic data and works offline. Use the arrows
or **Autoplay** to move through the deck. Every card exports at 1080 × 1350
using **Copy PNG** or **Download PNG**. Choose **Share card** for the aggregate
recap and links to LinkedIn, Facebook, and Instagram.

Use the same executable path with other commands, or add the extracted
`year-in-diff/bin/` directory to your PATH to run `year-in-diff` from anywhere.

<details>
<summary>Verify a download or build from source</summary>

Verify your platform archive with the GitHub CLI. For example:

```sh
gh attestation verify year-in-diff_darwin_arm64.zip --repo NimbleEngineer21/year-in-diff
```

macOS bundles ship without Apple notarization. For a verified archive you
trust, see [Apple’s Open Anyway instructions](https://support.apple.com/en-us/102445)
if macOS blocks the executable.

Build a development checkout with `go -C skills/year-in-diff build -o ../../year-in-diff .`.

</details>

## Install the skill

Extract the platform ZIP into your agent’s personal skill directory. The
archive creates a `year-in-diff/` folder with `SKILL.md` and the platform
executable in `bin/`. Start a fresh agent session and ask it to show the demo.

| Agent | Extract into |
| --- | --- |
| Codex, Gemini CLI, OpenCode | `~/.agents/skills/` |
| Claude Code | `~/.claude/skills/` |
| Copilot CLI and VS Code | `~/.copilot/skills/` |

On macOS or Linux, use `chmod u+x` on the official executable if a skill
installer copies it without its execute permission.

The setup commands below use [GitHub CLI to install the skill files](https://cli.github.com/manual/gh_skill_install).
For this route, put the executable from the platform ZIP on your PATH.
Each setup uses the same [Agent Skills package](skills/year-in-diff/SKILL.md).

<details open>
<summary><strong>Codex and ChatGPT desktop</strong></summary>

```sh
gh skill install NimbleEngineer21/year-in-diff year-in-diff --agent codex --scope user
```

In Codex, type `$year-in-diff` and ask to show the demo. In a ChatGPT desktop
session that can use local skills, look for `@year-in-diff`.
[Local skill setup](https://learn.chatgpt.com/docs/build-skills).

</details>

<details>
<summary><strong>Claude Code</strong></summary>

```sh
gh skill install NimbleEngineer21/year-in-diff year-in-diff --agent claude-code --scope user
```

Run `/year-in-diff show the demo`. [Claude Code skill setup](https://code.claude.com/docs/en/skills).

</details>

<details>
<summary><strong>Gemini CLI</strong></summary>

```sh
gh skill install NimbleEngineer21/year-in-diff year-in-diff --agent gemini-cli --scope user
```

Run `/skills list` and ask Gemini to show the Year in Diff demo. Gemini can
also install directly with
`gemini skills install https://github.com/NimbleEngineer21/year-in-diff.git --path skills/year-in-diff`.
[Gemini CLI skill setup](https://geminicli.com/docs/cli/skills/).

</details>

<details>
<summary><strong>GitHub Copilot CLI and VS Code</strong></summary>

```sh
gh skill install NimbleEngineer21/year-in-diff year-in-diff --agent github-copilot --scope user
```

Ask Copilot to show the Year in Diff demo. In VS Code, select the Copilot
harness and find the skill in **Chat: Open Customizations**.
[Copilot skill setup](https://docs.github.com/en/copilot/concepts/customizations/agent-skills) · [VS Code skill setup](https://code.visualstudio.com/docs/agents/reference/agent-skills-reference).

</details>

<details>
<summary><strong>OpenCode</strong></summary>

```sh
gh skill install NimbleEngineer21/year-in-diff year-in-diff --agent opencode --scope user
```

Ask OpenCode to load `year-in-diff` and show the demo. [OpenCode skill setup](https://opencode.ai/docs/skills/).

</details>

### ChatGPT or Claude chat

Run `year-in-diff demo --summary-only` for synthetic data, or
`year-in-diff live --summary-only` for your recap. Paste the output JSON into
the chat with the [selection prompt](examples/chatbot-prompt.md). Save the
returned selection and render it with the local executable. Your provider
credentials stay on your machine.

Workspace skill uploads can use the repository's instruction folder to guide
selection. The source archive contains instructions and source code, while the
platform release bundle provides the executable for local use.
[ChatGPT workspace skills](https://help.openai.com/en/articles/20001066-skills-in-chatgpt) · [Claude custom skills](https://support.claude.com/en/articles/12512180-use-skills-in-claude).

## Make it yours

Create a deck from whichever sources you use. GitHub code, Jira Cloud, Linear,
GitHub Issues, Confluence Cloud, and Notion are all optional. A GitHub CLI login
can supply GitHub credentials. See [source setup](skills/year-in-diff/references/setup.md)
for the other providers.

```sh
year-in-diff preflight
year-in-diff live --year 2026
```

The deck adapts to the data it finds. Browse the [card catalog](skills/year-in-diff/references/cards.md)
for examples including how your PRs get reviewed, direct pushes to the default
branch, and a return to a repo after a long gap.
GitHub can also show repository creations, dated archives, and previously
active personal repositories that went quiet. A local HTML deck
and ASCII file work without an agent. With an agent, the same computed summary
drives the choice of cards and their quips.

GitHub totals combine visible work from your personal repositories and
every organization your token can access. An optional percentile uses the
single organization you name. Each tracker or docs provider uses one configured
account, site, or workspace per run.

## Your data

Your recap uses activity attributed to your accounts. Repository labels are
masked by default. Commit-hour patterns and your organization PR percentile
are opt-in. Your share card contains aggregate counts.

The executable prints where the summary and raw response cache are stored, along
with a deletion command. Use `--no-cache` to skip raw response storage.
[Storage and privacy details](skills/year-in-diff/references/setup.md#modes-and-local-files).

## Feedback

Try the bundled demo first so we can reproduce install problems with synthetic data.
[Report a problem](https://github.com/NimbleEngineer21/year-in-diff/issues/new?template=bug-report.yml)
with your version, platform, and redacted error text.

## License and maintenance

[MIT](LICENSE). NimbleEngineer21 maintains the official repository. Forks and
independent adaptations are welcome under the license.
[Adapter guide and test commands](CONTRIBUTING.md).
