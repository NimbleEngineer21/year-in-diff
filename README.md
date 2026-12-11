# Year in Diff

**Your engineering year, one card at a time.**

Turn a year of pull requests, reviews, tickets, and docs into a personal deck.
Play it in your browser, revisit it in your terminal, or share a portrait PNG.

[![CI](https://github.com/NimbleEngineer21/year-in-diff/actions/workflows/ci.yml/badge.svg)](https://github.com/NimbleEngineer21/year-in-diff/actions/workflows/ci.yml)
[![MIT license](https://img.shields.io/badge/license-MIT-5942d2)](LICENSE)
[![Python 3.9+](https://img.shields.io/badge/Python-3.9%2B-305fa3)](#try-the-demo)

<p align="center">
  <img src="docs/demo.gif" alt="Animated Year in Diff demo with a portrait cover, yearly totals, review activity, a quiz, and the share card" width="420">
</p>

<p align="center"><em>Made with the built-in synthetic dataset.</em></p>

## Try the demo

From a checkout, run the demo with Python 3.9 or later. On Windows, use
`py -3` in place of `python3`.

```sh
python3 skills/year-in-diff/scripts/recap.py --demo
```

Open the HTML path it prints. Use the arrows to step through the cards or
select **Autoplay**. Choose **Share card** to jump to the portrait recap,
then **Copy PNG** or **Download PNG**. On browsers that support file sharing,
**Share image** opens your device's share menu. You can also open LinkedIn,
Facebook, or Instagram and attach the saved PNG to your post. The demo works
offline and every card exports at 1080 × 1350.

## Install the skill

The commands below use a recent [GitHub CLI with `gh skill`](https://cli.github.com/manual/gh_skill_install).
Each installs the same [Agent Skills package](skills/year-in-diff/SKILL.md).
Use the command for the agent you run.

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

Run the scripts locally and use the [copy-paste prompt](examples/chatbot-prompt.md)
with your `summary.json`. This works in an ordinary chat and keeps your
provider credentials on your machine. Python’s standard library powers the
skill on macOS, Linux, and Windows.

If your chat workspace offers skill uploads, make a ZIP from a Git checkout
of this repository. It contains the same skill as the commands above.

```sh
git archive --format=zip --output=year-in-diff.zip HEAD:skills
```

Upload it through your chat app's Skills or Plugins settings. Ask for the
synthetic demo, or run live collection locally and give the chat only your
reviewed summary. [ChatGPT workspace skills](https://help.openai.com/en/articles/20001066-skills-in-chatgpt) · [Claude custom skills](https://support.claude.com/en/articles/12512180-use-skills-in-claude).

## Make it yours

Create a deck from whichever sources you use. GitHub code, Jira Cloud, Linear,
GitHub Issues, Confluence Cloud, and Notion are all optional. A GitHub CLI login
can supply GitHub credentials. See [source setup](skills/year-in-diff/references/setup.md)
for the other providers.

```sh
python3 skills/year-in-diff/scripts/preflight.py
python3 skills/year-in-diff/scripts/recap.py --live --year 2026
```

The deck adapts to the data it finds. Browse the [card catalog](skills/year-in-diff/references/cards.md)
for examples ranging from a review duet to a three-line poem. A local HTML deck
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

The scripts print where the summary and raw response cache are stored, along
with a deletion command. Use `--no-cache` to skip raw response storage.
[Storage and privacy details](skills/year-in-diff/references/setup.md#modes-and-local-files).

## License and maintenance

[MIT](LICENSE). NimbleEngineer21 maintains the official repository. Forks and
independent adaptations are welcome under the license.
[Adapter guide and test commands](CONTRIBUTING.md).
