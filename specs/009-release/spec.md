# Feature Specification: Release 1.0

**Feature Branch**: `feature/009-release`

**Created**: 2026-12-27

**Status**: Draft

**Input**: User description: "009, signing in with Google skip for now." Scope taken from `docs/prd.md`: milestone 9 (Release), "Success
criteria", "Acceptance criteria", and "Backups" and "Public repository" under "Deployment".

This feature adds nothing for visitors or users. It proves that Penny keeps its promises, gives operators a way to survive the loss of a
server, and prepares version 1.0.0. The terms **user**, **admin**, **operator** and **slug** mean the same as in
[002](../002-links/spec.md), **click** the same as in [005](../005-analytics/spec.md), and **API key** and **connector** the same as in
[006](../006-rest-api/spec.md) and [007](../007-mcp-server/spec.md). In addition:

- A **backup** is one file with everything in Penny's database at one moment.
- The **maintainer** is the person who looks after the project and decides on releases.
- A **finding** is something the security review shows to be wrong or weaker than promised. It is **critical**, **high**, **medium** or
  **low**, as defined in FR-012.

## Clarifications

### Session 2026-12-27

- Q: Google sign-in (008) is skipped, but was part of v1. What happens to v1.0.0? → A: It ships without Google sign-in, which moves to
  "Later" in the PRD with its rules kept. The number 008 stays unused.
- Q: What does the release offer besides the source code? → A: Nothing. No ready-made connector files and no published server image.
- Q: How does the nightly backup work? → A: As documented and tested commands that the operator schedules. Penny gets no new part.
- Q: Where does the load test count as passed? → A: On the maintainer's computer, with Penny and its database held to the processor and
  memory of a small server. The same test can be repeated on a real server.
- Q: Why does Penny bring an HTTPS proxy (Caddy)? → A: It was optional, for servers without one. It is removed: the operator's own proxy or CDN
  provides HTTPS, and the guide says what it must do.
- Q: Which hosting and CDN companies may be named? → A: Two that the maintainer named are removed from all current files, and the setting made for one
  of them from the program. The history is not changed, so the names stay findable in earlier commits.
- Q: Should the project have CI? → A: Yes. This replaces the decision in 001 to have none. It repeats the checks before merging, and does nothing else.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Get every link back after losing the server (Priority: P1)

An operator follows the guide to back up Penny every night and keep the copies on another machine. One day the server is gone. They set up
Penny on a new one, restore the last backup, and the printed QR codes lead to the right pages again.

**Why this priority**: Losing the database means losing every printed QR code, which nothing can correct afterwards. No other part of this
feature protects something that cannot be replaced.

**Independent Test**: Fill Penny with links, clicks, users and API keys, take a backup with the documented commands, delete the whole
installation with its data, restore on a fresh one by the guide alone, and compare.

**Acceptance Scenarios**:

1. **Given** a running Penny, **When** the operator runs the documented backup command, **Then** one dated backup file is made while links keep
   working.
2. **Given** the documented schedule, **When** a night passes, **Then** there is a new backup on the server and a copy on another machine, and
   copies older than the documented number of days are gone from the server.
3. **Given** a backup and a new server with nothing on it, **When** the operator follows the restore steps, **Then** every link, slug, click,
   user, API key and audit entry from the moment of the backup is there.
4. **Given** the restored Penny, **When** someone opens a link, logs in with their old password or uses an API key, **Then** it works as
   before.
5. **Given** a restored Penny, **When** someone asks for a slug that was deleted before the backup, **Then** it is still refused.
6. **Given** a backup that fails, for example because the disk is full or the database is stopped, **When** the scheduled command ends,
   **Then** it reports failure, deletes no older backup, and leaves no incomplete file that looks like a good one.

---

### User Story 2 - Trust that nothing leaks before others rely on it (Priority: P1)

The maintainer has the whole product reviewed for security, as one piece rather than feature by feature. Each promise about privacy, access and
secrets is checked, what is wrong is corrected, and what is accepted is written down.

**Why this priority**: Each feature was reviewed alone. Mistakes between features have not been looked for, and 1.0 invites others to rely on
Penny.

**Independent Test**: Go through the list of promises in FR-010, try to break each one on a running Penny, and see a result for each in the
report, with no open critical, high or medium finding.

**Acceptance Scenarios**:

1. **Given** the finished review, **When** the maintainer reads the report, **Then** each area in FR-010 has a result and says how it was
   checked.
2. **Given** a critical, high or medium finding, **When** it is corrected, **Then** an automated test fails without the correction.
3. **Given** a low finding that is not corrected, **When** the maintainer reads the report, **Then** it gives the reason, and the maintainer has
   agreed to it.
4. **Given** the parts that Penny is built from, **When** they are compared with public lists of known weaknesses, **Then** none that affects
   Penny is left.
5. **Given** the complete history of the repository, **When** it is searched, **Then** it holds no real domain, server address, credential or
   personal data, apart from what the maintainer has knowingly accepted, such as the name on a commit.

---

### User Story 3 - Know that links are fast enough (Priority: P2)

The maintainer runs one documented command that sends visitors to Penny at the promised rate, and sees whether redirects are fast enough and
whether clicks were lost.

**Why this priority**: Speed is a promise of the PRD and was so far only checked briefly. A failure here means more work, but loses no data.

**Independent Test**: Run the command on a computer with Docker and read the result: passed or failed, with the measured figures.

**Acceptance Scenarios**:

1. **Given** Penny and its database held to the size in FR-015 and filled as in FR-016, **When** 100 redirects per second run for 10 minutes,
   **Then** 95% are answered in under 20 milliseconds and none fails.
2. **Given** the same run, **When** the clicks are counted afterwards, **Then** fewer than 0.1% are missing, and none is counted twice.
3. **Given** the same load, **When** Penny is stopped in the normal way, **Then** the clicks of every redirect that it answered are in the
   figures after it starts again.
4. **Given** a target that is missed, **When** the test ends, **Then** it says which one and by how much, and reports failure.
5. **Given** another server, **When** the maintainer runs the same test against a Penny there, **Then** the documentation says how, and warns
   against doing so on an installation that is in use.

---

### User Story 4 - Start and keep up to date with only the documentation (Priority: P2)

Someone finds Penny, understands from the README what it is and is not, and has it running in minutes. Months later, they move to a newer version
without fear for their links.

**Why this priority**: The documentation grew feature by feature and still describes a product under construction. A release is what strangers
judge it by.

**Independent Test**: On a computer that never had Penny, follow the README from a fresh copy to a first working link, with a clock running. Then
follow the update steps from an older version with data.

**Acceptance Scenarios**:

1. **Given** a computer with Docker, **When** someone follows only the README, **Then** they have a first working link in under 10 minutes.
2. **Given** the README, **When** a stranger reads its beginning, **Then** they learn what Penny does, for whom, and what it leaves out,
   and that the first number of the version changes when an update needs manual work.
3. **Given** a running older version with data, **When** the operator follows the update steps, **Then** they make a backup first, and
   afterwards everything is still there.
4. **Given** an update that goes wrong, **When** the operator follows the steps to go back, **Then** the older version runs again with the data
   from the backup.
5. **Given** any command, setting or address in the README, the deployment guide or the settings example, **When** it is tried, **Then** it
   works as described.
6. **Given** someone who finds a weakness, **When** they look for how to report it, **Then** the repository tells them a private way.

---

### User Story 5 - Release version 1.0.0 (Priority: P3)

The maintainer sees in one place that every promise for v1 was checked, and publishes the version with a few documented steps.

**Why this priority**: It only makes sense after the other stories.

**Independent Test**: Read the list of checks, find a result for each criterion of the PRD, and follow the release steps up to the point where
the maintainer decides.

**Acceptance Scenarios**:

1. **Given** the PRD, **When** the maintainer opens the list of release checks, **Then** each success criterion and acceptance criterion has a
   result and how it was checked.
2. **Given** a check that failed, **When** the maintainer reads the list, **Then** it is shown as failed, and the feature is not called
   finished.
3. **Given** all checks passed, **When** the maintainer follows the release steps, **Then** version 1.0.0 marks exactly the state that was
   checked, with notes on what it contains.
4. **Given** the finished feature, **When** nobody has asked for the release, **Then** nothing is merged into `main`, tagged or published.

### Edge Cases

**Backup and restore**

- **Links created after the last backup**: they are lost, and Penny no longer knows their slugs, so someone could take one again. The guide says
  so, and advises an extra backup before printing.
- **Restoring over a Penny that already holds data**: the guide starts from an empty database, and warns that restoring replaces what is there.
- **A backup from an older version**: restores into a newer Penny, which brings the data up to date when it starts.
- **A backup from a newer version than the Penny that is running**: not supported. The guide says to use at least the version that made it.
- **The settings file is lost with the server**: the guide names what must be kept besides the backup (the settings and a logo), and that they
  belong somewhere safe, apart from the backups.
- **The new installation has another database password**: the restore works all the same.
- **The other machine cannot be reached**: the backup stays on the server, and the command reports failure.
- **Someone gets hold of a backup**: it holds password hashes, email addresses and all links. The guide says to keep it private, and how to keep
  others from reading it.
- **Penny is run by a hosting panel** that starts Compose files itself: the guide gives the commands that differ, without naming a product.
- **An operator still uses the removed setting or the removed HTTPS proxy when updating**: the update steps say what to change before the update, so that
  Penny keeps running and stays reachable over HTTPS.

**Load test**

- **The computer is busy or too slow to send 100 requests per second**: the test says that the rate was not reached, and does not count as
  passed.
- **The test is started by mistake against a Penny in use**: by default it only uses an installation of its own, which it removes afterwards,
  and never touches another one's data.

**Review and release**

- **A finding needs a change to the product's behaviour**: the PRD is changed first, after the maintainer agrees.
- **Something private is found in the history**: the maintainer decides, because rewriting history affects every copy. A credential also
  counts as stolen and is replaced.
- **A weakness is known in a part of Penny but cannot be reached through it**: noted with the reason. The part is still updated if a corrected
  version exists.
- **A correction is made after a check has passed**: the checks it may affect are repeated.

## Requirements *(mandatory)*

### Functional Requirements

**Backup and restore**

- **FR-001**: The deployment guide MUST give commands that make one backup file with all of Penny's data, without stopping Penny. They
  MUST need nothing that the server does not already have for running Penny, except a way to copy files to another machine.
- **FR-002**: The guide MUST show how to run the backup every night, copy it to another machine, and delete copies on the server after a
  stated number of days.
- **FR-003**: A failed backup or copy MUST end with an error that a scheduler can notice. It MUST NOT delete an older backup or leave an
  incomplete file under the name of a finished one.
- **FR-004**: The guide MUST give steps to restore a backup on a new server, and to check afterwards that it worked.
- **FR-005**: A restore MUST bring back every link, including which slugs were used by deleted links, and all clicks, users, passwords, API
  keys and audit entries.
- **FR-006**: The guide MUST name what a backup does not contain, that everything since the last one is lost, what this means for slugs and
  printed codes, and that backups must be kept private.
- **FR-007**: The guide MUST advise trying a restore from time to time without touching the running Penny, and show how.
- **FR-008**: Backup and restore MUST be carried out once in full by the written steps alone, with the result recorded: what was compared,
  that it matched, and how long the restore took.

**Security review**

- **FR-009**: The whole product MUST be reviewed, not only what changed last: dashboard, redirects, API, connector, server command,
  supplied configuration and documentation.
- **FR-010**: The review MUST cover at least: first setup; login, sessions and login limits; what each role and API key can reach;
  forged requests from other websites; injected text in pages, files and database requests; where links may lead; link passwords; visitor
  addresses and proxy headers; secrets in logs, errors and the database; protective headers and caching; excessive requests; and what the
  supplied installation exposes to the internet.
- **FR-011**: Every part that Penny is built from and shipped with, the supplied images included, MUST be compared with public lists of known
  weaknesses. The command for this MUST join the checks before merging.
- **FR-012**: Findings MUST be rated. **Critical**: a stranger can reach data or take control. **High**: a user can go beyond their rights,
  or a secret or visitor address is exposed. **Medium**: a protection can be got around, but harm needs further conditions. **Low**:
  everything else.
- **FR-013**: Critical, high and medium findings MUST be corrected before the feature is finished, each with an automated test that fails
  without the correction, or a repeatable check where a test is not possible. Low ones MUST be corrected or accepted by the maintainer with
  a reason.
- **FR-014**: The report MUST be kept with this feature. It MUST NOT describe an uncorrected weakness in a way that helps to exploit it, or
  hold anything private.

**Load test**

- **FR-015**: One documented command MUST run the load test with Docker as the only requirement. Penny and its database together MUST be held to one
  processor core and 1 GB of memory. The program that sends the requests MUST run outside this limit.
- **FR-016**: The test MUST use an installation of its own, filled with at least 10,000 links and 1 million earlier clicks, and send
  visitors with varying addresses and browsers to many different links.
- **FR-017**: It MUST hold 100 redirects per second for 10 minutes and report the rate reached, the time within which 50%, 95% and 99% were
  answered, the number of failures, and how many clicks were expected and recorded. It MUST end with an error if a target was missed.
- **FR-018**: The result MUST be recorded with this feature, with the date, the state of the code and the kind of computer.
- **FR-019**: If the target is missed, the cause MUST be corrected and the test repeated. The target MUST NOT be lowered without a change to
  the PRD.

**Documentation**

- **FR-020**: The README MUST describe a finished product: what Penny does, for whom, what it leaves out on purpose, how to start, and where to
  find the rest. It MUST NOT promise Google sign-in or call Penny unfinished.
- **FR-021**: The documentation MUST say how to see which versions exist, how to update to one with a backup first, and how to go back.
- **FR-022**: It MUST say what a version number promises: which changes are safe, and that a new first number means manual work or
  something that no longer works the same.
- **FR-023**: Every command, setting, address and link in the README, the deployment guide and the settings example MUST be tried or compared with
  the product, and corrected where it differs. What cannot be tried here, such as a real CDN, MUST be listed for the maintainer.
- **FR-024**: The repository MUST say how to report a weakness privately, without publishing a personal address.
- **FR-025**: There MUST be a list of changes, starting with what 1.0.0 contains and its known limits.

**Release**

- **FR-026**: Each success criterion and acceptance criterion in the PRD MUST have a recorded result: passed or failed, how it was checked, and
  which automated test covers it, if one does.
- **FR-027**: The complete history, not only the current files, MUST be checked for real domains, server addresses, credentials and personal
  data. The maintainer MUST decide on each hit.
- **FR-028**: The steps to publish a version MUST be documented. Merging into `main`, tagging and publishing are done by the maintainer or at
  their explicit request, and MUST NOT be part of finishing this feature.
- **FR-029**: This feature MUST NOT add anything to the dashboard, API or connector. Changes there are limited to correcting findings.

**Removals**

- **FR-030**: Penny MUST NOT bring an HTTPS proxy any more. The deployment guide MUST say what a proxy in front of it has to do, with one complete
  example that provides HTTPS.
- **FR-031**: No current file of the repository, earlier specifications and settings included, and no new commit message may name the two companies
  that the maintainer named. General advice from those parts MUST stay, worded for any CDN or hosting panel.
- **FR-032**: The preset for one of them MUST be removed. Any CDN MUST still work by naming its headers, as today. If the removed preset is still
  set, Penny MUST refuse to start and say which values are allowed.
- **FR-033**: The update steps MUST tell operators how to replace the preset and the HTTPS proxy before they update. Replacing the preset MUST NOT
  interrupt Penny, and replacing the proxy at most for the moment of switching over.

**CI**

- **FR-034**: Every push and every pull request MUST automatically run the checks under "Before merging" in the README, with the same commands and
  versions. The load test is not one of them, because shared computers give no reliable times.
- **FR-035**: CI MUST only read the repository. It MUST hold no secrets, and MUST NOT deploy, tag, publish or change anything, also for a pull
  request from a stranger. Any part of it made by others MUST be fixed to an exact state that cannot be changed afterwards. The only
  exceptions are the system of CI's runner and the lists of known weaknesses, which cannot sensibly be fixed, and the images of Go,
  Alpine and Postgres, which Penny is built and shipped with, and the build frontend that the `Dockerfile` names
  (`# syntax=docker/dockerfile:1`): these keep a version tag, so that they get security updates by themselves.
- **FR-036**: The checks for known weaknesses MUST also run once a week without a push, because new ones become known while nothing changes.

### Key Entities

- **Backup**: one file with all data at one moment. Has a date and is private.
- **Security report**: the areas reviewed, how, and the findings, each with a rating and what was done about it.
- **Load test result**: the measured figures, the targets, the conditions, and passed or failed.
- **List of release checks**: each criterion of the PRD, its result and its evidence.
- **Version**: a number, the exact state of the code it marks, and notes. The first is 1.0.0.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: After the loss of the whole installation, someone who follows only the guide has Penny running again on a prepared machine within 30
  minutes, with 100% of the links, slugs, clicks, users and API keys of the backup.
- **SC-002**: With one scheduled backup a day, no more than 24 hours of changes can be lost.
- **SC-003**: At 100 redirects per second for 10 minutes on the size of a small server, 95% are answered in under 20 milliseconds, none
  fails, and fewer than 0.1% of clicks are lost.
- **SC-004**: No critical, high or medium finding is open, and each low one is corrected or accepted with a reason.
- **SC-005**: No known weakness that affects Penny is left in the parts it is built from, on the day the feature is finished.
- **SC-006**: Someone who has never used Penny gets from a fresh copy to a first working link in under 10 minutes with only the README.
- **SC-007**: An update from the state before this feature to the new one, by the written steps, keeps 100% of the data. So does going back
  to the backup.
- **SC-008**: 100% of the PRD's success and acceptance criteria have a recorded result, and all are passed.
- **SC-009**: A search of all files and the complete history finds nothing private that the maintainer has not knowingly accepted.
- **SC-010**: A search of all current files for the two company names finds nothing.
- **SC-011**: A server that used the removed preset is updated by the written steps and afterwards still tells visitors apart by address.
- **SC-012**: A push with a failing test, a lint error or a secret is shown as failed on GitHub, and a correct one as passed, within 15 minutes.

## Assumptions

**Left out**

- Google sign-in. The PRD now lists it under "Later". Nothing is prepared for it.
- Ready-made connector files and a published server image, also under "Later". The README's commands for building both stay.
- Backups made by Penny itself, a page for them, or a message when one fails. The scheduler's own reporting has to do.
- Showing the version in the dashboard or by a command. An operator sees it from the copy of the repository they run.

**Choices where the PRD is silent**

- One processor core and 1 GB of memory count as a small server.
- Backups on the server are kept for 14 days. How long copies elsewhere are kept is up to the operator.
- Copying to another machine is shown with one common tool over an encrypted connection. Other storage works too, but is not described.
- Medium findings block the release as well, because Penny is small enough to correct them.
- The review is done with the project's own means. An outside audit is not part of it.
- The restore is tested on the maintainer's computer with a separate, empty installation in place of a new server.

**Only the maintainer can do**

- Try Penny behind a real CDN, and with a phone and a printed code.
- Repeat the load test on a real server, if wanted. It is not required for 1.0.0.
- Merge into `main`, which triggers deployment, and tag and publish 1.0.0.

**Dependencies**

- Builds on 001 to 007, all merged into `dev`.
- The PRD's open questions about the final domain, the time zone and the GitHub path do not block 1.0.0. The documentation
  uses neutral examples until they are settled.
- The PRD was updated with this specification: Google sign-in moved to "Later", the HTTPS proxy and one CDN preset are gone, the release is source code only, and the load test runs with
  the processor and memory of a small server.
