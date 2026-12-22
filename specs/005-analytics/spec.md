# Feature Specification: Click analytics

**Feature Branch**: `feature/005-analytics`

**Created**: 2026-12-22

**Status**: Draft

**Input**: User description: "005 in prd". Scope taken from `docs/prd.md`: milestone 5 (Analytics), section F, with the
click rules of section C, the country lookup of "Behind a CDN", and sorting by clicks of section B.

This feature counts visits to short links and shows people what became of them: how many, when, from where, and whether
they came from a printed code. The terms **visitor**, **user**, **admin**, **operator**, **owner** and **slug** mean the
same as in [002](../002-links/spec.md). In addition:

- A **click** is one visit that Penny sent to a link's destination.
- A **bot** is a known crawler, or a service that fetches links to show a preview.
- **Unique visitors** are the different visitors seen on one day. Over several days, the days are added up, so a person who
  comes back on another day counts again.

[002](../002-links/spec.md) and [003](../003-qr-expiry-password/spec.md) call this feature 004. It became 005 when admin
oversight was added.

## Clarifications

### Session 2026-12-22

- Q: May visitors from before a restart be counted a second time as unique visitors that day? → A: Yes. The daily secret stays in memory only; total clicks stay exact.
- Q: Should a deleted link's past clicks still count in the overview and the CSV file? → A: No. They disappear from all figures, and the delete confirmation warns about it and suggests disabling instead.
- Q: Should people be able to switch bot clicks on in the figures? → A: No. Bots are always left out, and a line under the total says how many clicks were left out.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - See how a link is doing (Priority: P1)

A marketer has shared a link. They open its page and see how many people used it, on which days, from which countries,
sites and devices, and how many scanned the printed code.

**Why this priority**: This is the reason for the feature. Recording clicks correctly, without slowing down or breaking
a redirect, is part of it, and everything else only presents the same clicks in another way.

**Independent Test**: Open one link a known number of times, with different browsers, referring sites and with
`?src=qr`. Wait a minute and compare the link's page with what was done.

**Acceptance Scenarios**:

1. **Given** a link, **When** a visitor is sent to its destination, **Then** its page counts one more click within
   60 seconds.
2. **Given** a link, **When** someone gets its password page, its fallback address, a "not found" or "no longer
   available" page, or sends a `HEAD` request, **Then** nothing is counted.
3. **Given** a link's page, **When** its owner chooses 24 hours, 7, 30 or 90 days, or their own first and last day,
   **Then** every figure on the page covers exactly that range.
4. **Given** a range of 24 hours, **When** the owner looks at the clicks over time, **Then** they see them by hour. For
   every other range they see them by day, including the days without clicks.
5. **Given** clicks in the range, **When** the owner reads the page, **Then** they see total clicks, unique visitors, the
   top countries, devices, browsers, operating systems and referring sites, and how many clicks came from the QR code.
6. **Given** a visitor who opens a link three times on Monday and once on Tuesday with the same browser and address,
   **When** the owner looks at both days, **Then** they see 4 clicks and 2 unique visitors, and the page explains that a
   returning visitor counts again on another day.
7. **Given** a link pasted into a chat app that fetches a preview, **When** the owner looks at the figures, **Then** the
   fetch is not in them, and a line under the total says that one click by a bot is not included.
8. **Given** a protected link opened through its printed code, **When** the visitor enters the right password, **Then** one
   click is counted, as coming from the QR code.
9. **Given** a link without clicks in the range, **When** its owner opens its page, **Then** it says so instead of showing
   empty charts.

---

### User Story 2 - Compare links and campaigns (Priority: P2)

A user opens an overview of all their links to see which did best, and narrows it to one tag to judge a campaign. In the
list of links, they see the clicks of each and sort by them.

**Why this priority**: One link's figures are useful alone, but a campaign usually has several links. It needs the
recorded clicks of story 1.

**Independent Test**: Create links with two tags, open them a known number of times, and compare the overview for each
tag, the top links and the order of the list with those numbers.

**Acceptance Scenarios**:

1. **Given** several links with clicks, **When** the user opens the overview, **Then** they see the same figures as on a
   link's page for all their links together, and the 10 links with the most clicks in the range.
2. **Given** links with the tag `summer`, **When** the user filters the overview by it, **Then** every figure covers only
   links that have this tag now.
3. **Given** a visitor who opened two of the user's links on the same day, **When** the user looks at the overview,
   **Then** they count as one unique visitor there, and as one on each link's own page.
4. **Given** the top links, **When** the user selects one, **Then** they arrive on its page with the same range.
5. **Given** the list of links, **When** the user opens it, **Then** each row shows the link's clicks since counting began,
   without bots. They can sort by them in both directions, together with any search and filter.
6. **Given** a chosen range and filters, **When** the user reloads the page or sends its address to themselves, **Then** the
   same view opens.

---

### User Story 3 - Take the numbers elsewhere (Priority: P2)

A user downloads the clicks as a file for a report or a spreadsheet, with the range and filters they are looking at.

**Why this priority**: Reports are usually written outside Penny. Without it, people copy numbers by hand.

**Independent Test**: Download the file for a range and a tag, open it in a spreadsheet, and compare the sums with the
overview. Repeat with a link whose title starts with `=`.

**Acceptance Scenarios**:

1. **Given** an overview with a range and filters, **When** the user downloads the CSV, **Then** it has one row for each
   link and day with clicks, and the clicks add up to the total on the page.
2. **Given** a link's page, **When** the user downloads the CSV there, **Then** it covers only that link.
3. **Given** a title that starts with `=`, `+`, `-` or `@`, **When** the file is opened in a spreadsheet, **Then** the title
   appears as text and nothing is run.
4. **Given** titles and tags in non-Latin letters, or with commas, quotes and line breaks, **When** the file is opened in a
   spreadsheet, **Then** they appear unchanged and in the right column.

---

### User Story 4 - Oversee everyone's figures (Priority: P2)

An admin sees the figures of every link, or of one person's links. A user sees only their own. When a person leaves, their
figures move with their links.

**Why this priority**: It follows the roles of the PRD. A mistake here would show people figures that are not theirs.

**Independent Test**: With two users and an admin who all have clicked links, compare what each sees in the overview, on
the links' pages and in the files. Then remove one user and compare again.

**Acceptance Scenarios**:

1. **Given** links of several people, **When** an admin opens the overview, **Then** it shows their own links. They can
   switch to all links or to one person's, as in the list.
2. **Given** someone else's link, **When** an admin opens its page, **Then** they see its figures and can download them.
3. **Given** someone else's link, **When** a user asks for its figures or its file by address, **Then** the answer is the
   same as for a link that does not exist.
4. **Given** a user, **When** they ask for the overview or the file of all links or of another person by address, **Then**
   they get only their own.
5. **Given** a user whose links have clicks, **When** an admin removes the user, **Then** the clicks move with the links
   and count as before.

---

### User Story 5 - Know the country (Priority: P3)

The operator runs Penny behind a CDN that reports each visitor's country, or gives Penny a country database, or neither.
Penny works in every case and shows "Unknown" when it cannot tell.

**Why this priority**: Country is one of several breakdowns. All others work without any setup.

**Independent Test**: Visit a link with a country header from a trusted and an untrusted address, then with only the
database, then with neither, and compare the recorded countries.

**Acceptance Scenarios**:

1. **Given** a CDN that reports the country, **When** a visit arrives from a trusted proxy, **Then** that country is
   recorded.
2. **Given** a visit from an address that is not trusted, **When** it carries a country header, **Then** the header is
   ignored.
3. **Given** no usable header and a country database, **When** a visit arrives, **Then** the country is looked up from the
   visitor's address.
4. **Given** neither, **When** a visit arrives, **Then** it counts as usual with the country "Unknown".
5. **Given** the configured database file is missing or unreadable, **When** Penny starts, **Then** it starts, redirects
   and counts, and the log warns once with the name of the setting.

### Edge Cases

**Counting**

- **The same visitor opens a link twice at once**: two clicks, one unique visitor.
- **People behind one shared address with the same browser**: they count as one unique visitor. One person with a phone and
  a laptop counts as two. This is accepted, and the page says that unique visitors are an estimate.
- **A visitor opens a link before and after midnight**: they count once on each day.
- **The database cannot be written for a while**: redirects are not affected. Clicks are kept and written later, up to a
  fixed number; beyond it, new ones are dropped and the log says how many.
- **Penny is restarted or updated**: clicks that are not written yet are written before it stops. If it is killed or
  crashes, those of the last moments are lost.
- **Penny is restarted during the day**: a visitor from before may count as a new one that day, so unique visitors can be
  slightly too high. Total clicks are not affected.
- **A write fails halfway**: no click is counted twice, and the total in the list never differs from the recorded clicks.
- **A link is deleted between the visit and the write**: this causes no error, and other clicks are not affected.

**What a visit says about itself**

- **No or an unknown browser name**: the click counts, with "Unknown" for what cannot be told.
- **A bot that pretends to be a browser**: it counts as a person. Only known bots can be told apart.
- **A link opened only by bots in the range**: the page says that there were no clicks, and how many by bots were left out.
- **No referring site**, or one that is not a web address: the click appears as "None or unknown".
- **A very long or malformed referrer, browser name or country**: it cannot break a redirect or the page, and is shown as
  text only.
- **A CDN reports a country code for "unknown" or for an anonymising network**: it counts as "Unknown".
- **The mark is `?src=QR`, appears twice or comes with other parameters**: only a `src` of exactly `qr` counts as a scan.
  Anyone can add it to an address by hand; this is accepted.

**Looking at figures**

- **The clocks change**: a day has 23 or 25 hours, and no click is lost or counted twice.
- **The operator changes the time zone**: clicks keep their moment and are grouped into the new days. Unique visitors of
  earlier days may change slightly.
- **A custom range that ends before it starts, or holds an impossible date**: a clear message next to the field, and no
  figures for a different range.
- **A custom range that reaches into the future**: it is shown up to now.
- **More countries or sites than the list shows**: the rest are added up as "Other", so that the parts make up the total.
- **A deleted link**: its clicks disappear from the overview and the file with it, also for past days. The person was warned
  before deleting.
- **A disabled or expired link**: its clicks stay visible.
- **A tag is added or removed**: earlier clicks follow the link's tags of today.
- **The operator deletes old clicks by hand**: ranges no longer hold them, while the total in the list stays. The
  documentation says so.

## Requirements *(mandatory)*

### Functional Requirements

**What counts**

- **FR-001**: Penny MUST record one click for every visit that it sends to a link's destination, also after the right
  password was entered. Password pages, wrong passwords, fallback redirects, error pages, the bare domain and `HEAD`
  requests MUST NOT be recorded.
- **FR-002**: A redirect MUST NOT wait for a click to be recorded, and MUST NOT fail or change because recording fails.
- **FR-003**: A click MUST appear in all figures within 60 seconds under normal operation.
- **FR-004**: Clicks that wait to be written MUST be limited in number. When the limit is reached, new ones MUST be dropped
  and the log MUST say how many, without naming a link or visitor. A regular stop MUST write all waiting clicks first.
- **FR-005**: A failed write MUST be tried again, and MUST NOT lead to a click being counted twice.
- **FR-006**: Links that existed before this feature MUST keep working unchanged and start with zero clicks.

**What is stored**

- **FR-007**: Each click MUST store the time, link, country, device type, operating system, browser, domain of the referring
  site, whether it came from the QR code, whether it was a bot, and an anonymous visitor mark. Nothing else about the
  visitor MUST be stored; in particular not the full browser name or the full referring address.
- **FR-008**: Visitor addresses MUST NOT be written to the database or the logs. The visitor mark MUST be made from the
  address, the browser name and a random secret that is replaced every day, so that no one can find the address from it or
  recognise a visitor on another day. The secret MUST be held in memory only, never in the database, a file or the logs.
- **FR-009**: Counting MUST NOT set a cookie or run a script in the visitor's browser.
- **FR-010**: A visit counts as coming from the QR code when its address has `src` with exactly the value `qr`. This MUST
  also hold when the visitor has to enter a password first.
- **FR-011**: The referring site MUST be stored as its domain only. Penny's own password page MUST NOT appear as one.
- **FR-012**: Known bots and link previews MUST be recorded, marked as bots, and left out of every figure and file.

**Country**

- **FR-013**: The country MUST come from the CDN's header if there is one, otherwise from the local country database,
  otherwise it is "Unknown".
- **FR-014**: The country header MUST be trusted only under the rules for the visitor-address header of 001. For Cloudflare
  it MUST be known without setup, and the operator MUST be able to name another one.
- **FR-015**: The country database MUST be optional and supplied by the operator as a file. If it is configured but cannot be
  read, Penny MUST start without it and warn. The file MUST NOT be part of the repository or the image.
- **FR-016**: The documentation MUST describe how to get and update the country database with a free account, which CDN
  settings affect counting, and what deleting old clicks by hand does.

**Figures**

- **FR-017**: A link's page MUST show, for the chosen range: total clicks, unique visitors, clicks over time, the top
  countries, devices, browsers, operating systems and referring sites, and clicks from the QR code compared with all
  others.
- **FR-018**: An overview, reachable from the main navigation, MUST show the same figures for all links the person has
  chosen to see, and the 10 links with the most clicks in the range. It MUST be filterable by one tag.
- **FR-019**: The ranges MUST be 24 hours, 7, 30 and 90 days, and a custom first and last day. The default is 30 days. A
  range of days includes today, and the last day of a custom range is included in full.
- **FR-020**: Clicks over time MUST be shown by hour for the range of 24 hours and by day for all others, with zero where
  there were none. Days and hours MUST follow the instance time zone, which is named on the page.
- **FR-021**: Unique visitors MUST be counted per day of the instance time zone and added up over the range. On the overview,
  a visitor of several links on one day MUST count once. The page MUST explain that a returning visitor counts again on
  another day, and that the number is an estimate.
- **FR-022**: Each breakdown MUST show at most 10 entries, the largest first, with their number and share of clicks, and the
  remainder as "Other".
- **FR-023**: Link page and overview MUST say under the total how many clicks by bots were left out for the same range and
  filters. If there were none, nothing is said. There is no way to include them.
- **FR-024**: The range and filters MUST be part of the page's address.
- **FR-025**: The list of links MUST show each link's clicks since counting began, without bots, and MUST be sortable by them
  in both directions, together with the search and filters of 002.

**File**

- **FR-026**: Overview and link page MUST offer a CSV file for the current range and filters, with one row for each link and
  day with clicks: day, short address, title, tags, owner, clicks and unique visitors. Its clicks MUST add up to the total on
  the page.
- **FR-027**: Any cell that starts with `=`, `+`, `-` or `@` MUST be changed so that spreadsheets show it as text. Common
  spreadsheets MUST show non-Latin letters correctly.

**Permissions**

- **FR-028**: Users MUST see figures and files only for their own links. Admins MUST see those of every link, with the "My
  links / All links" choice and owner filter of the list, starting with their own.
- **FR-029**: A user who asks for figures of someone else's link MUST get the same answer as for a link that does not exist.
  The overview and its file MUST never contain links the person may not see, whatever the address says.
- **FR-030**: When a user is removed, the clicks MUST stay with the links that move to the admin.
- **FR-031**: Deleted links and their clicks MUST NOT be part of any figure, top links or file, whatever the range. The
  delete confirmation MUST say so, and MUST suggest disabling the link to keep its figures.

**Quality**

- **FR-032**: Automated tests MUST cover what counts and what does not, QR visits with and without a password, bots, unique
  visitors within and across days, the edges of ranges and days with a clock change, the order and trust of country sources,
  permissions for every figure and file, dropped clicks, retried writes, and writing before a stop. Those that depend on the
  database MUST use a real one.
- **FR-033**: New and changed pages MUST follow the shared style, keyboard, phone and security rules of 001. Nothing may load
  from another site. Every number shown in a chart MUST also be available as text.

### Key Entities

- **Click**: one visit sent to a destination, with the details of FR-007. Belongs to one link. Never changed, and kept until
  the operator deletes it.
- **Visitor mark**: recognises the same browser at the same address within one day, and is useless afterwards.
- **Link** (from 002): now also has its number of clicks since counting began, without bots.
- **Range**: the time that figures cover, either the last 24 hours or whole days in the instance time zone.
- **Country database**: an optional file from the operator that says which country an address belongs to.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: At 100 visits per second on a small server, fewer than 0.1% of clicks are lost, and 95% of redirects are still
  answered by Penny in under 20 milliseconds. (Measured formally in 009; a quick local check is enough here.)
- **SC-002**: Redirects keep working at the same speed while clicks cannot be written.
- **SC-003**: A click appears in the figures within 60 seconds in every test.
- **SC-004**: A user answers "how many people used this link last week, and from which country most?" in under 15 seconds,
  starting from the list.
- **SC-005**: For the same range and filters, the total, the clicks over time, each breakdown and the file all add up to the
  same number, in every test.
- **SC-006**: With 1 million recorded clicks, every page with figures appears within 3 seconds for a range of 90 days.
- **SC-007**: After a full run through every story, a search of the database and logs finds no visitor address, full browser
  name or full referring address.
- **SC-008**: No request by a user returns a figure or a row that includes another person's link.
- **SC-009**: In a set of at least 20 known crawlers and link previews and 20 common browsers, all are told apart correctly.
- **SC-010**: Every new page passes an automated accessibility check with no serious problems, in light and dark, and has
  no sideways scrolling on a screen 360 pixels wide.

## Assumptions

**Left to later features**

- Figures through the API and MCP server arrive with 006 and 007.
- The formal load test arrives with 009.
- Summaries of old clicks, automatic deletion after some time, and other metrics are under "Later" in the PRD and are not
  built.

**Choices where the PRD is silent**

- The number in the list covers all time, while a link's page covers a range. Both are labelled so.
- After a password page, the site the visitor came from is not known, and the click counts as "None or unknown".
- Visits by a link's owner or an admin count like any others.
- Device types are desktop, mobile, tablet and unknown. Browsers and operating systems are shown without versions.
- Subdomains of a referring site are separate entries.
- Figures are not refreshed while a page is open. There is no comparison with an earlier period.
- For a range of 24 hours, the file still has one row per link and day, with only the clicks of those 24 hours.
- Looking at or downloading figures is not written to the audit log.

**Dependencies**

- Builds on 001 (visitor addresses behind a proxy, settings, shared style), 002 (links, redirects, list), 003 (link page,
  time zone, `?src=qr`, password page) and 004 (what an admin may do with someone else's link).
- Which country header ArvanCloud sends is an open question in the PRD. Until it is confirmed, the operator names the header
  or uses the country database.
- The country database needs a free account with its provider, which the operator creates.
