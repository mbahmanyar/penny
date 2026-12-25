# Feature Specification: MCP Server

**Feature Branch**: `feature/007-mcp-server`

**Created**: 2026-12-23

**Status**: Draft

**Input**: User description: "007 MCP server: PRD section H." Scope taken from `docs/prd.md`: milestone 7 (MCP server), section H,
with the API key rules of "Roles" and section G.

This feature lets people create links with UTM fields, and ask how their links do, by talking to an AI assistant.
The terms **user**, **admin**, **operator**, **owner** and
**slug** mean the same as in [002](../002-links/spec.md), **click**, **bot** and **unique visitors** the same as in
[005](../005-analytics/spec.md), and **API key**, **active** key and **held** link the same as in [006](../006-rest-api/spec.md). In
addition:

- An **assistant** is an AI program on a person's own computer that can use tools through the Model Context Protocol (MCP).
- A **tool** is one action that Penny offers to an assistant.
- The **connector** is Penny's own program started as `penny mcp`. The assistant starts it on the person's computer, and it passes each
  tool call on to the API of the deployed Penny.

## Clarifications

### Session 2026-12-23

- Q: Section H gives the tools fewer inputs than the API supports. Which should be added? → A: UTM fields and expiry when updating a
  link, a first and last day for figures, and a way to get the next page of the list. The first was dropped again, see below.
- Q: How do people get the connector for their own computer? → A: The README gives a command that builds it as a single file for
  Windows, macOS or Linux, without installing Go. Ready-made downloads can come with the release in 009.
- Q: What is the connector for? → A: Only for creating links with UTM fields and for reading analytics. Updating links was dropped.
- Q: Which analytics? → A: Everything in the dashboard: all figures of a link, and the overview across one's own links with the tag filter
  and the top links. The API gets one new address for the overview.
- Q: What does creating UTM links automatically mean? → A: The assistant works out the UTM fields by naming rules in the tool's
  description and shows the person what it used. Source, medium and campaign are required.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Get a link with the right UTM fields by asking for it (Priority: P1)

A user prepares a campaign with the help of an assistant. They say "make a link to our summer sale for Instagram". The assistant works out the
source, medium and campaign, creates the link, and answers with the short address and the UTM fields it used. The link is in the user's
dashboard like any other.

**Why this priority**: This is the smallest useful whole: a connected assistant that saves typing five fields by hand. Every other story needs
the connection.

**Independent Test**: Build the connector, enter it in an assistant with the address of Penny and a key, ask for a link for a campaign, open
the short address, and see the UTM fields in the address it leads to and in the dashboard.

**Acceptance Scenarios**:

1. **Given** the connector entered in an assistant with Penny's address and an active key, **When** the assistant starts, **Then** it
   offers exactly four tools: create a link with UTM fields, list links, get a link's figures, and get the overview.
2. **Given** a key that may write, **When** the assistant creates a link from a destination, source, medium and campaign, **Then** the link
   belongs to the key's owner, and the assistant gets its short address, link ID and UTM fields.
3. **Given** a new link, **When** someone opens its short address, **Then** they reach the destination with the UTM fields added.
4. **Given** a call without a source, medium or campaign, or with an empty one, **When** it is sent, **Then** nothing is created, and the
   assistant learns which are missing and to work them out or ask the person.
5. **Given** a request that says where a link will be used and for what, **When** the assistant reads the tool's description, **Then** it can
   fill in all required fields in the same style each time, without asking for each one.
6. **Given** the same, **When** the assistant also sends a term, content, slug, title, tags or an expiry, **Then** they are saved as if they
   were typed into the form.
7. **Given** a slug that was ever used, **When** the assistant asks for it, **Then** nothing is created, and it learns that the slug is
   taken, so that it can suggest another.
8. **Given** several inputs that are wrong, **When** the assistant sends them, **Then** nothing is created, and it learns what is wrong
   with each, by the names that the tool uses.

---

### User Story 2 - Connect without being left guessing (Priority: P1)

A user sets up the connector from the documentation. If the address or key is wrong, or Penny cannot be reached, they are told what to
correct. Their key does not end up anywhere it should not.

**Why this priority**: The connector has no page of its own. Without clear messages, a small typing mistake looks like a broken product.

**Independent Test**: Follow the documentation on a computer that has never seen Penny. Then start the connector with each setting
missing or wrong, with a revoked key, and with Penny stopped, and read what the person and the assistant are told.

**Acceptance Scenarios**:

1. **Given** a computer with Docker but without Go, **When** a person runs the documented command for their system, **Then** they get one
   file that runs there and needs no other files.
2. **Given** a missing or malformed setting, **When** the connector starts, **Then** it stops at once with a message that names the
   setting and says what is expected, without showing the key.
3. **Given** a revoked, expired or unknown key, **When** the assistant uses any tool, **Then** it learns that Penny did not accept the
   key and that its owner should check it in Penny's settings.
4. **Given** a Penny that cannot be reached, **When** the assistant uses a tool, **Then** it learns so within half a minute, and the next
   call works once Penny is back, without restarting anything.
5. **Given** a key that may only read, **When** the assistant tries to create a link, **Then** it learns that the key may only read, and
   nothing is created. Listing and figures work.

---

### User Story 3 - Ask how links and campaigns do (Priority: P1)

A user asks "how did the newsletter links do in November, and which was the best?" The assistant reads the overview for that tag, and answers
with the same numbers as the dashboard. For one link, it can say everything that the link's page shows.

**Why this priority**: Reading analytics is the other half of what the connector is for.

**Independent Test**: With 120 links of several tags and known clicks, compare the overview and the figures of single links with the dashboard
for every range, with and without a tag. List links by search, tag and status, and go through all pages.

**Acceptance Scenarios**:

1. **Given** a link with clicks, **When** the assistant asks for its figures for a range or from one day to another, **Then** it gets every
   figure that the link's page shows for the same range: total clicks, unique visitors, clicks over time, countries, devices, browsers,
   operating systems, referring sites, clicks from the QR code, and how many clicks by bots were left out.
2. **Given** several links, **When** the assistant asks for the overview, **Then** it gets the same figures for all the person's own links
   together, and the 10 links with the most clicks, as the Analytics page shows them.
3. **Given** a tag, **When** the assistant asks for the overview with it, **Then** only links with that tag count.
4. **Given** no range, **When** the assistant asks for figures, **Then** they cover 30 days, and the answer says which period and time
   zone they are for.
5. **Given** a search text, a tag and a status, **When** the assistant lists links with them, **Then** it gets the same links as the
   dashboard, newest first, each with its link ID, short address, title, destination, UTM fields, status and clicks.
6. **Given** more links than fit in one answer, **When** the assistant gets the list, **Then** the answer says how to get the rest, and
   following it to the end gives every link exactly once.
7. **Given** nothing that matches, **When** the assistant lists links or asks for the overview, **Then** it gets an empty list or zeros, not
   an error.

---

### User Story 4 - Let an assistant in without giving up control (Priority: P2)

An admin connects an assistant to their own account. Whatever it is asked, or misunderstands, it cannot change or delete a link, read or set a
link password, or see anyone else's links or figures.

**Why this priority**: The limits come mostly from the API and from what the tools leave out. This story proves that they hold.

**Independent Test**: With an admin's key and links of an admin and a user, call every tool, with the ID of the user's link and with an ID that
does not exist, and compare the answers. Try to send a password, and look for any way to change or delete.

**Acceptance Scenarios**:

1. **Given** an admin's key and another person's link, **When** the assistant asks for its figures, **Then** the answer is the same as for a
   link that does not exist.
2. **Given** an admin's key, **When** the assistant lists links or asks for the overview, **Then** only the admin's own links are in it, also
   among the top links.
3. **Given** any tool, **When** the assistant sends an input that the tool does not have, such as a password, **Then** the call is refused,
   the input is named, and nothing is created.
4. **Given** a link with a password, **When** the assistant gets the link, **Then** it learns that there is a password, but not which.
5. **Given** an assistant that asks before risky actions, **When** it reads the list of tools, **Then** it can tell the three that only read
   from the one that creates something.

### Edge Cases

**Setting up**

- **Penny's address is entered with a slash at the end**: accepted. With a path, a user name or without `https://` or `http://`: a clear
  message at startup.
- **An address with `http://`**: accepted only for the person's own computer, such as `localhost`. Anywhere else the key could be read on
  the way, so the connector refuses to start and says why.
- **The address leads somewhere else**, for example because the domain moved: the connector does not follow and does not send the key
  there. The message says to correct the address.
- **What answers is not Penny**, such as another website or a CDN's browser challenge: the assistant learns that no Penny answered at that
  address, without the page's content.
- **The person starts `penny mcp` by hand in a terminal**: it waits for an assistant, as the documentation says. Ending it works as usual.
- **The server's settings, such as the database address, are missing**: they are not needed and not asked for.
- **`penny` without `mcp`, and `penny admin reset-password`**: unchanged.

**Using the tools**

- **The connection breaks while a link is being created**: the assistant learns that the link may or may not exist, and to look before
  trying again. The connector never repeats a call by itself.
- **The limit of 120 requests per minute is reached**: the assistant learns how many seconds to wait.
- **An expiry without a time zone**: refused with an example of the correct form, because the moment would be a guess.
- **An expiry in the past, a tag with a comma, a slug that is reserved**: the same messages as from the API.
- **A first or last day together with a range that is not custom, or only one of the two**: refused, with what is expected.
- **More than 100 links asked for at once**: refused, and the allowed numbers are named.
- **A damaged page marker**: refused, and the assistant learns to start again without one.
- **Someone asks to change, disable or delete a link**: there is no tool for it. The descriptions say that this is done in the dashboard. That
  is also how a wrong UTM field is corrected.
- **It is not clear what a link is for**: the descriptions tell the assistant to ask, rather than to make up a campaign.
- **A required UTM field is missing and other inputs are wrong as well**: the missing and unknown inputs are named first, and the others when
  the assistant tries again.
- **The person names the UTM values themselves**: they are used as given.
- **The destination already has UTM fields**: as when creating it in the dashboard.
- **A tag that no link has**: the overview is empty, as in the dashboard.
- **Texts that are far too long for one request**: refused, and the assistant learns to shorten them.
- **Text in titles or the names of referring sites that reads like an instruction**: passed on as data in its field, never as part of
  Penny's own explanations. Visitors can influence the names of referring sites.
- **Something goes wrong inside Penny**: the assistant learns that it failed, without details of the inside.

**Running**

- **The assistant is closed**: the connector ends too, and leaves nothing running.
- **Penny on the server is newer than the connector**: fields it does not know do not disturb it.

## Requirements *(mandatory)*

### Functional Requirements

**Connector**

- **FR-001**: The same Penny program MUST act as the connector when started as `penny mcp`. It MUST talk to the assistant over standard
  input and output, and listen on no network address.
- **FR-002**: The connector MUST do everything through the API of 006. It MUST NOT need or use the database or any setting of the server.
- **FR-003**: It MUST take Penny's address from `PENNY_URL` and the key from `PENNY_API_KEY`, and from nowhere else. In particular, the
  key MUST NOT be accepted on the command line.
- **FR-004**: If a setting is missing or malformed, it MUST stop at once with an exit code that signals an error, and a message for each
  such setting. The message MUST NOT contain the key.
- **FR-005**: An `http://` address MUST be refused unless it is the person's own computer. The connector MUST check the server's
  certificate for `https://`, and MUST NOT follow a redirect to another address.
- **FR-006**: The connector MUST start even if Penny cannot be reached, and MUST NOT need a restart when Penny comes back.
- **FR-007**: Standard output MUST carry nothing but the protocol. Messages for people go to standard error.
- **FR-008**: The key MUST NOT appear in any message, tool answer or log. Slugs, destinations and search texts MUST NOT be logged.
- **FR-009**: The connector MUST store nothing on the computer, and MUST end when the assistant closes the connection.

**Tools**

- **FR-010**: The connector MUST offer exactly these tools, with the inputs in section H of the PRD: `create_utm_link`, `list_links`,
  `get_link_stats` and `get_overview_stats`.
- **FR-011**: There MUST NOT be a way to change or delete a link, to set or read a link's password, or to manage users or keys.
- **FR-012**: Each tool MUST describe what it does and each input, with allowed values, limits and the form of times, so that an
  assistant can use it without other documentation. Tools that only read MUST be marked as such, and `create_utm_link` as one that
  only adds.
- **FR-013**: Inputs MUST follow the rules of the API, which decides whether they are valid, except for FR-014. An input that a
  tool does not have MUST be refused by name, and nothing is created.
- **FR-014**: `create_utm_link` MUST need a destination and the UTM source, medium and campaign, none of them empty, and MUST return the new
  link with its UTM fields. Its description MUST give rules for working them out: small letters with hyphens between words; the source is where
  the link is placed, the medium is the kind of channel, the campaign is what it is for; names that earlier links use are used again; if the
  purpose is not clear, ask. It MUST tell the assistant to show the person the fields it used.
- **FR-015**: `list_links` MUST offer the search, tag and status filters of the API, together, newest first. It MUST return 25 links
  unless asked for another number, up to 100, and MUST say how to get the next page or that there is none.
- **FR-016**: `get_link_stats` and `get_overview_stats` MUST offer the ranges of 005: 24 hours, 7, 30 and 90 days, and custom with a first and
  last day. They cover 30 days if none is given. They MUST return every figure that the dashboard shows for the same link or links, with the
  period and its time zone. The descriptions MUST say that bots are left out and that unique visitors are an estimate that adds up days.
- **FR-017**: `get_overview_stats` MUST cover all links of the key's owner, or those with one tag, and nobody else's. It MUST also return the
  10 links with the most clicks, each with its link ID, short address, title, clicks and share. The API MUST offer this overview at the address
  in section G of the PRD, for keys that may read, under the rules of 006, and its description MUST include it.
- **FR-018**: A returned link MUST have at least its link ID, short address, slug, title, destination, tags, UTM fields, status, expiry,
  whether it has a password, and clicks. For a held link, it MUST also say that an admin switched it off, and the reason if there is one.

**Errors**

- **FR-019**: A call that fails MUST be reported to the assistant as failed, with a text that says what is wrong and, where someone can do
  something about it, what. When several inputs are wrong, each MUST be named as the tool names it.
- **FR-020**: These cases MUST be told apart: key not accepted, key may only read, link not found, slug taken, inputs wrong, limit
  reached with the seconds to wait, Penny not reachable, something other than Penny answered, and an error inside Penny.
- **FR-021**: Someone else's link MUST get the same answer as one that does not exist.
- **FR-022**: A call MUST end within 30 seconds, with an answer or an error. The connector MUST NOT repeat a call by itself. If it is not
  known whether a link was created, the error MUST say so.
- **FR-023**: One failed call MUST NOT end the connector or affect other calls.

**Documentation**

- **FR-024**: The README MUST give one command for each of Windows, macOS and Linux that builds the connector as a single file, for common
  processor types, with Docker as the only requirement.
- **FR-025**: The README MUST show how to enter the connector in an assistant, with an example that has a neutral address and no real key,
  and what to check when it does not work.
- **FR-026**: The README MUST say that the assistant's settings file holds the key as plain text and must not be shared, recommend a key
  of its own for each assistant and a read-only one where that is enough, and advise letting the assistant ask before it creates a link.
  It MUST also say that link data, including destinations and figures, goes to the assistant and whoever provides it.

**Quality**

- **FR-027**: Automated tests MUST run the tools against the real API with a real database. They MUST cover every tool and input, a
  read-only, revoked and expired key, someone else's links and figures with a user's and an admin's key, each case in FR-020,
  unknown inputs, and that the key appears in no output. They MUST also check that the list of tools is exactly that of FR-010.

### Key Entities

- **Connector**: runs on a person's computer for one assistant. Has Penny's address and one API key, and keeps nothing.
- **Tool**: a name, a description, inputs, and whether it only reads. There are four.
- **Overview** (from 005): unchanged, and now also in the API, limited to the links of the key's owner.
- **API key** (from 006) and **Link** (from 002, 003 and 004): unchanged. Nothing new is stored on the server.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Someone with a running Penny and an assistant, but who has never used the connector, gets a first link with UTM fields by
  asking for it in under 10 minutes, with only Penny's own documentation.
- **SC-002**: In a run of 10 everyday requests in plain words, covering all four tools, an assistant completes at least 9 without the
  person having to explain how a tool works.
- **SC-003**: For the same input, the tools and the API accept and refuse the same values and save the same link, in every test.
- **SC-004**: For the same links and range, every number from the tools equals the one in the dashboard.
- **SC-005**: No tool call with any key, an admin's included, returns or confirms the existence of another person's link, or counts its
  clicks, in any test.
- **SC-006**: No tool call changes or deletes a link that exists, or sets or reveals a link password, in any test.
- **SC-011**: In 10 requests that say where a link will be used and for what, the assistant fills in source, medium and campaign without being
  asked for them at least 9 times, and gives the same channel the same source and medium each time.
- **SC-007**: For every case in FR-020, a person who reads only the message can say what to do next.
- **SC-008**: The connector adds less than a tenth of a second to a call, compared with the same request to the API.
- **SC-009**: After a full run through every story, a search of all output, answers and logs finds no key and no link password.
- **SC-010**: The connector works in at least two different assistants, and its file runs on Windows, macOS and Linux.

## Assumptions

**Left to later features, or not built**

- Ready-made downloads are not part of this feature. They can come with the release in 009.
- Remote MCP with sign-in through the browser is listed under "Later" in the PRD.
- Not built as tools: updating, disabling and deleting links, QR codes, fallback addresses and the CSV file. All of them are in the dashboard,
  and all but the CSV file in the API.
- Plain short links without UTM fields are not created through the connector. The dashboard and API do that.

**Choices where the PRD is silent**

- All four tools are offered even if the key may only read, because the API does not tell a program what its key may do. The refusal says
  why.
- An `http://` address on a home or office network is refused as well. Someone who runs Penny there needs HTTPS to use the connector.
- Changes made through an assistant are not in the audit log, like all changes to one's own links.
- An admin's key gives an overview of the admin's own links only. Everyone's links together are in the dashboard.
- The naming rules for UTM fields are fixed in the description. Settings for a naming scheme of one's own are not built.
- One connector serves one Penny and one key. For two, a person enters it twice.
- Penny asks for no confirmation before a change. Whether to ask is up to the assistant, which FR-012 helps to decide.
- Building the connector needs a copy of the repository. Someone without one can be given the finished file, which contains no key.

**Dependencies**

- Builds on 006 (API, keys, limit, errors), and through it on 002 to 005. The API gets one new address and does not change otherwise.
- The PRD was updated with this specification: the four tools and what they return, the overview in the API, and how to build the connector.
