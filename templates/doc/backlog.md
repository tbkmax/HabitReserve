(After first edit this file, delete the instruction)
# Backlog Documentation Prompt

Create and maintain a practical, implementation-ready backlog for this project.

## Important

Every backlog creation should be ask from user, don't add or change anything before asking user.
Don't create ANY backlog if didn't ask the user
Still need to Create backlog.md files there, just leave it blank if there isn't any to write

## Goals

- Don't create ANY backlog if didn't ask the user
- Capture unfinished work, known defects, technical debt, documentation gaps, and operational improvements.
- Make each item specific enough that a developer can understand the desired outcome without reconstructing the request from scattered notes.
- Preserve the project's architecture, security model, compatibility requirements, and user-facing behavior.

## Requirements

For every backlog item, include:

- Don't create ANY backlog if didn't ask the user
- **Title:** a short, action-oriented summary.
- **Problem or opportunity:** what is missing, broken, risky, or worth improving.
- **Desired outcome:** the observable result that defines completion.
- **Scope:** the affected services, packages, pages, clients, migrations, configuration, or documentation.
- **Acceptance criteria:** testable success conditions, including validation, authorization, error handling, and compatibility cases where relevant.
- **Dependencies and risks:** prerequisites, migration concerns, rollout risks, and any behavior that must not regress.
- **Verification:** the focused tests, checks, or manual flows that should be run.
- **Priority:** explain the urgency using impact, user value, security, reliability, and effort rather than an unexplained label.

## Writing rules

1. Don't create ANY backlog if didn't ask the user
2. Base items on the current repository and its authoritative documentation.
3. Do not duplicate completed work or describe speculative implementation details as facts.
4. Separate independent tasks and identify dependencies explicitly.
5. Prefer small deliverables that can be reviewed and verified independently.
6. For security, data-loss, account-lifecycle, or schema work, state the required safeguards and rollback or recovery considerations.
7. Mark questions and decisions that require product or operator input instead of silently choosing a behavior.
8. Keep completed items out of the active backlog, or clearly label them in a history section.

## Output

Don't create ANY backlog if didn't ask the user

Return Markdown organized by priority or workstream. Use checkboxes for actionable items and keep each item self-contained. Include a short “How to use this backlog” section if the document will be used by multiple contributors.