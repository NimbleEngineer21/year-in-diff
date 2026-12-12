# Card catalog

The summary contains only eligible IDs. Choose from that list. Cover and share
bookend a deck. Choose 12–18 when sufficient data is available. Keep quips to
one short sentence. Describe a change in activity without assigning a cause.

| Card ID | What the script measures |
| --- | --- |
| `cover` | The selected local calendar year |
| `totals` | Available headline activity totals |
| `percentile` | With opt-in, the viewer's PR percentile among org members who opened a PR |
| `prs` | The viewer's pull requests opened in the year |
| `merges` | The viewer's pull requests merged in the year |
| `reviews_given` | Submitted reviews by the viewer on someone else's PR |
| `reviews_received` | Submitted reviews from others on the viewer's PRs |
| `workflow` | PRs opened by the viewer, grouped by the observed review path through the recap period. Each PR counts once. A review from another human takes precedence, then an unavailable reviewer, automation, self-review, and no recorded review. |
| `direct_pushes` | Recorded ordinary pushes by the viewer to the current default branch of repositories checked. PR merges, force pushes, and deployments are separate events. |
| `commits` | Visible GitHub authored commits |
| `tickets` | Tickets opened within the viewer's issue scope |
| `tickets_done` | Tickets resolved or closed within the viewer's issue scope |
| `docs` | Pages created or last edited by the viewer |
| `top_repos` | Up to five repositories by opened PRs, authored commits and reviews given |
| `repo_lifecycle` | GitHub-recorded creations, dated archives on personally owned non-fork repositories, and previously active personal repositories without visible work this year |
| `outside_repos` | Repositories outside the viewer’s personal account, the viewer’s PRs, reviews and commits there, and the subset GitHub detects as licensed public repositories |
| `new_org_work` | Organizations present in this year’s fetched code activity and absent from the prior-year data, when prior-year organization work is visible |
| `repo_range` | Distinct repositories across those same activities |
| `taste_shift` | Highest-activity repository for each quarter with visible work, when leaders differ |
| `first_repo` | A repository active this year and absent from the visible prior year |
| `rare_repo` | A repository with a single contribution this year |
| `deep_cut` | A single-activity return to a repository from the prior year |
| `repo_comeback` | Longest gap of at least 90 local calendar days between a viewer's visible contributions to the same repo, with the return in the recap year |
| `year_over_year` | PRs opened, commits authored, and reviews given across both years |
| `review_duet` | The viewer's busiest mutual review exchange, counted in both directions |
| `code_twin` | Repositories shared in the viewer's exchanges with one review collaborator |
| `commit_mix` | Commit prefixes using the Conventional Commits categories and other |
| `chronotype` | Opt-in local-hour histogram of authored commits |
| `monthly` | Monthly totals of the viewer's opened PRs, reviews given, commits, tickets and pages |
| `peak_month` | The highest-activity month from that same series |
| `active_days` | Distinct local dates with work in that same series |
| `streak` | Longest run of consecutive local active dates |
| `weekdays` | Active dates grouped by weekday |
| `projects` | Ticket activity grouped by project |
| `spaces` | Pages grouped by space or Notion parent |
| `archetype` | The largest activity category in the viewer's mix |
| `quiz` | Multiple-choice question with an answer computed from the summary |
| `haiku` | Three lines about the year |
| `share` | Aggregate highlight stats formatted for a portrait PNG |
| `empty` | A compact state when the connected sources return no eligible activity |

First repo, deep cut, and year-over-year cards require visible prior-year work.
The review duet and code twin display shared activity without partner names.
Comeback cards use the reporting and preceding calendar years and honor repo
label masking. Default HTML exports can extend the replay with unused cards
that are eligible for export. Explicit selections define their own replay.
Percentile ties count halfway through the tied group. The renderer assigns each
selected card its own motif and rotates adjacent gradients.

Repository inactivity represents a gap in the viewer's recorded work. Archive
counts use GitHub's archive timestamps. Organization comparisons use work
activity and do not infer membership dates.
