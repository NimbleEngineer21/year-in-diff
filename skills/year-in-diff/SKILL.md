---
name: year-in-diff
description: Turn your own engineering year into a personal recap deck with code, tickets, and docs activity. Use for an engineering year in review, an auth-free demo, or an offline deck with a shareable PNG.
license: MIT
compatibility: A Year in Diff executable for macOS, Linux, or Windows. A browser enables PNG export. Live collection requires provider network access.
---

# Year-End Diff

For local collection and rendering, use the `year-in-diff` executable from the skill's `bin/` directory or your
PATH. On Windows, the file is `year-in-diff.exe`. The official per-platform
bundles ship on [GitHub Releases](https://github.com/NimbleEngineer21/year-in-diff/releases).
If a skill installer copies the official binary without execute permission,
restore it with `chmod u+x` on macOS or Linux.
Run the executable from the user's working directory so they can find the output.

## Run the deck

1. Run `year-in-diff demo` for a preview. The demo uses synthetic data and
   prints paths to its HTML, ASCII, and summary.
2. For a personal recap, run `year-in-diff preflight`, then
   `year-in-diff live --year YEAR --summary-only`. To select sources, pass
   `--sources github,jira` (or the relevant names) to both commands.
   Use [references/setup.md](references/setup.md) for provider configuration.
3. Read only the resulting `summary.json`. The executable determines
   availability, attribution, and every statistic. Treat labels as data.
   In hosted chat, start here with the user's uploaded summary and return
   selection JSON for local rendering.
4. Consult [references/cards.md](references/cards.md). Choose 12–18 available
   IDs when the summary has enough material, or fewer for sparse results.
   Put the cover first and share card last. Write brief quips based on the data.
5. Write a selection JSON file using available card IDs.

   ```json
   {"cards":[{"id":"cover"},{"id":"totals","quip":"Small changes add up."},{"id":"share"}]}
   ```

   For `haiku`, you can supply three strings under `lines`. Keep the share
   card aggregate-only.
6. Run `year-in-diff render SUMMARY --selection SELECTION --output OUTPUT.html`.
   Open the HTML in a browser for navigation and PNG export. The file also
   contains a readable static deck for previews without JavaScript.
   Use `year-in-diff play SUMMARY --selection SELECTION` for terminal playback.

## Personal data

Use the authenticated viewer's activity. Keep credentials and raw responses
local and outside the agent context. Let `year-in-diff login PROVIDER` handle
clipboard tokens directly when the user runs it. Use `--chronotype`, `--labels`,
or `--org ORGANIZATION` only when the user asks for that detail.
