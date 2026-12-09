# My Work

My Work is a personal issue workspace for following releases and milestones from intake through test preparation and validation. Home shows release trackers, upcoming checkpoints, and recent work. The combined queue groups linked milestones while individual milestone intake remains available.

Choose a repository and GitHub milestone, then select **Assigned to me**, **Unassigned**, or **Entire milestone**. For assigned work, Runway can use the authenticated GitHub account or a username you enter. Labels are optional. Pulling reads the milestone and its issues from GitHub; it does not edit GitHub.

Runway creates or reuses a local bucket for the repository and milestone. Open issues without an existing package receive a starter package linked to the issue, except those labeled **QA/None**. Existing plans and sessions are preserved. Existing packages already filed in another bucket keep their placement; unfiled packages matching the milestone are filed with it when the bucket is first created. Issues that leave the selected scope remain visible as departed issues, and their packages stay in the library.

The issue list links directly to its GitHub issue and opens the linked package or offers to create one. Coverage means that an open issue has at least one saved case. The stages distinguish planning, reproduction, and validation. **Validated** is Runway session evidence; **Closed on GitHub** is the issue state. Neither state implies the other.

The remaining-work chart records up to 60 observations for the same repository, milestone, owner scope, username, and labels. Changing any of those starts a separate trend. Snapshots and package organization are stored locally; **Refresh issues** reads current GitHub ownership, milestone membership, labels, and state without creating or deleting packages. Opening My Work, returning to the app, and completing a readiness scan also refresh the scope (routine focus refreshes are limited to once per minute). **Refresh & prepare** additionally creates missing starter packages. Issues labeled **QA/None** remain available in the “QA not required” filter and are excluded from remaining QA work and missing-preparation counts. The milestone form is collapsible and the searchable GitHub chooser can be hidden.

Use [Issue Packages](issue-packages.md) to edit plans, manage bucket placement, and export individual packages or the full library.

From a connected AI client, ask “Which of my assigned issues have fixes ready to test?” Runway can check GitHub for current assignments, look up each issue in the saved readiness briefing and suggest a next check when an observation is missing. [Start with assigned work](assistant.md#start-with-assigned-work)

The daily briefing above the milestone intake reports observed build availability, **QA template found on GitHub**, and missing locally saved test cases. Enable automatic scans in Settings, or use **Scan now**. Reports retain their scope and time across restarts; their scope refresh updates the intake snapshot while preserving package placement. See [Issue readiness](issue-readiness.md) for evidence rules and scan limits.

## Release trackers

Home now keeps release trackers above recent work. A tracker groups multiple GitHub milestones, their package buckets, and an editable release schedule. Choose **Add tracker** and a release month (the current month is suggested). The name defaults to “October 2026”, for example, and remains editable. Optionally upload the whole release planner to fill the chosen release’s dates, review the editable checkboxes, and create the tracker. Milestone linking, notes, holidays, and custom dates are available under **More options**; they are not required to create a tracker. Each milestone has its own owner scope. Saving verifies new milestone links against GitHub and prepares starter packages using the same placement-preserving rules as individual milestone intake.

Dates, notes, holidays, and archive status belong to Runway. Editing them does not change GitHub. **Refresh issues** updates linked issue snapshots without replacing local dates or creating additional packages. Existing individual milestone intake and daily scanning remain available under the My Work disclosures. Select a linked milestone and choose **Scan this milestone** to use it as the daily scan scope.

My Work combines issues across active trackers, deduplicates shared issues, and filters by release and milestone. Click an issue title to inspect its description, saved cases, and actions beside the queue. Readiness observations show compact rows; expand workflow and evidence when needed. Archived trackers are excluded from the combined queue. Deleting a tracker removes its schedule and links while preserving package buckets and test evidence.

The schedule editor includes checkboxes for Bug complete, Feature complete, Code freeze, Charts QA sign-off, Charts UnRC, Charts release, and Release. New trackers select Bug complete by default; all options can be unchecked, renamed, and edited. Unchecked checkpoints keep their saved details but disappear from timelines and countdowns. Custom dates have the same on/off control. Existing trackers retain their current enabled dates.

Shared checkpoints apply to every linked milestone. A milestone-specific checkpoint with the same name overrides the shared checkpoint for that milestone. Working-day counts use Monday–Friday, exclude today, include the target date, and skip the tracker's explicit holiday dates. Holidays are entered as YYYY-MM-DD; planner holiday mentions are not automatically applied to your calendar.

To import the release schedule, download the **Tentative Release Planning** document from Confluence as a Word export (`.doc`) and upload it in the tracker. **Import plan** also accepts DOCX files, text files, and pasted text. Runway reads the document on your device and proposes dates with excerpts from the plan. Review the proposals, choose the dates to add, then save the tracker. For matching checkpoints, Runway shows the existing dates and leaves unchanged dates unselected.

Files can be up to 20 MB. For `.doc` files, use Confluence’s text-based Word export. Use full dates such as `16 Oct 2026`, `October 16, 2026`, or `2026-10-16`. Ambiguous numeric dates are not guessed. Complex table layouts can mix labels, so review every proposed checkpoint before applying it.

Month-scoped imports use the planner’s release heading and year, not just the month of each date: November feature-complete dates in October stay with November. Only release checkpoints are proposed automatically; holiday and lifecycle notes are excluded. If no release headings are available, the importer explicitly reports calendar-month matching for review. Changing the month while creating a tracker rescans the uploaded plan and replaces its imported dates. Identified product versions are suggestions for milestone linking, not verified GitHub links.
