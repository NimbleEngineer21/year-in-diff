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
then **Copy PNG** or **Download PNG**. The demo works offline with no setup,
and every card exports at 1080 × 1350.

## Install the skill

The commands below use a recent [GitHub CLI with `gh skill`](https://cli.github.com/manual/gh_skill_install).
Each installs the same [Agent Skills package](skills/year-in-diff/SKILL.md).
Use the command for the agent you run.

<details open>
<summary><strong>Codex</strong></summary>

```sh
gh skill install NimbleEngineer21/year-in-diff year-in-diff --agent codex --scope user
```

Type `$year-in-diff` and ask to show the demo. [Codex skill setup](https://learn.chatgpt.com/docs/build-skills).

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

For a chat interface that can’t load a local skill, run the scripts yourself
and use the [copy-paste prompt](examples/chatbot-prompt.md). Python’s standard
library powers the skill on macOS, Linux, and Windows.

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
