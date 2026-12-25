# Research: REST API

Based on the code as of 2026-12-23. No new technology is introduced, so nothing here needed a trial.

## The key

- **Decision**: `penny_` and 32 characters from Go's `crypto/rand.Text`, which uses `A-Z` and `2-7`. Stored as SHA-256 in a unique column.
- **Rationale**: 32 such characters hold 160 random bits, so guessing is hopeless and a slow password hash would only cost time on every
  request. The fixed prefix lets secret scanners recognise a leaked key.
- **Alternatives considered**: letters in both cases, which needs code of our own for no real gain; argon2id, made for weak passwords.

## Looking up the key

- **Decision**: one query per request finds the key and its owner, and leaves out revoked and expired keys and deactivated owners.
- **Rationale**: revoking and deactivating then work with the next request, as sessions already do. A text without the right form is
  refused without a query.
- **Alternatives considered**: keeping keys in memory, which must be emptied in the right moments.

## Last use

- **Decision**: a separate update, only when the stored time is empty or more than a minute old. If it fails, the log says so and the
  request continues.
- **Rationale**: the spec allows 5 minutes. A write per request would be waste, and a busy key would lock its own row.

## Last day of a key

- **Decision**: a `date`, compared with today's date in the instance time zone.
- **Rationale**: the spec wants the day to follow the zone when it changes. A stored moment would not.
- **Alternatives considered**: `expires_at` as a moment, as the PRD had it. The PRD was changed.

## Own links only

- **Decision**: a user found through a key carries the mark `OwnLinksOnly`. A new method `SeesAllLinks` is true for admins without the
  mark, and replaces `IsAdmin` in `internal/links` wherever it decides which links can be seen: get, lock, list, count and tags.
  `IsAdmin` stays for the question whether a held link may be activated.
- **Rationale**: the services stay the only place for permissions, and `internal/analytics` gets the limit through `links.Get`. Someone
  else's link is then "not found" and never "only the owner can change this".
- **Alternatives considered**: treating the person as a plain user, which would stop admins from activating a held link that became their
  own (FR-022); a check in each handler, which is easy to forget.

## Partial changes

- **Decision**: `links.Patch` takes only the fields that were sent, and checks only those. Under the row lock it puts them into the stored link, checks the
  expiry and a hold again against that row, and saves everything, status included, in one transaction. `Edit` becomes a patch with every field.
- **Rationale**: merging under the lock keeps two simultaneous changes to different fields. Sharing the code keeps the rules the same.
- **Passwords**: a new one is checked and hashed before the lock is taken.
- **Past expiry**: an unchanged expiry stays allowed, also when it was sent again. A changed one must be in the future.
- **Alternatives considered**: reading the link in the handler and calling `Edit`, which loses changes made in between.

## Null, empty and missing

- **Decision**: a missing field stays as it is. `null` and `""` empty the title, a UTM field, the expiry or the fallback address; `null` and
  `[]` empty the tags. For `password`, only `null` removes it, and `""` is refused. The destination and status cannot be emptied.
- **Rationale**: an empty password usually means that a program's variable was not set. Removing protection for it would go unnoticed.

## Reading JSON strictly

- **Decision**: the body is first read into named raw parts, then each known field into its type. Everything left over is an unknown field.
- **Rationale**: this names every wrong field at once and tells `null` from missing. Go's own `DisallowUnknownFields` stops at the first.
- **Query parameters**: unknown or repeated ones are refused as well. A misspelt `tag` would otherwise list everything.
- **Content type**: not checked. A body that is not JSON is refused anyway.

## Going through the list

- **Decision**: the marker for the next page holds the creation time and ID of the last link sent, as base64. The query continues after them
  in the order of creation time and ID, both descending. One link more than asked for is read, to know whether there is a next page.
- **Rationale**: new links appear before the marker and move nothing. The existing index on owner, creation time and ID fits. The marker is
  not signed: the owner is always taken from the key, so an invented one shows only the person's own links.
- **Alternatives considered**: page numbers, which repeat a link when another is added; the ID alone, which need not follow the
  creation time exactly.
- **Filters** are not part of the marker. The program sends them again with each page.

## Limiting requests

- **Decision**: the sliding window of `internal/attempts` gets a method that counts a request at once. The key's ID is what it counts for.
- **Rationale**: at most 120 in any 60 seconds, which is what SC-008 asks for, and it already works out the time to wait. Refused
  requests are not counted, so a program that keeps trying gets through again.
- **Alternatives considered**: counting per clock minute, which lets twice the limit through around the change; `golang.org/x/time/rate`, whose
  bursts also allow more than the limit in a minute.

## Errors

- **Decision**: one function writes all errors of the API. The shared `errorPage` and `unknownPage` call it when the address starts with
  `/api/`. Other methods on a known address are 404, like everywhere in Penny.
- **Wrong fields**: status 422 with code `invalid_fields` and a `fields` object, from field name to message. UTM fields are named
  `utm.source` and so on.
- **A taken slug**: 409 with its own code. For the pages it stays a message next to the field.
- **401** answers carry `WWW-Authenticate: Bearer`, as the HTTP standard asks.

## Calls from other websites

- **Decision**: no CORS headers. The check against forms from other sites skips `/api/`.
- **Rationale**: a browser does not send the `Authorization` header to another site without permission, and nothing under `/api/` accepts a
  cookie. So there is nothing for the check to protect.

## The description

- **Decision**: `internal/web/openapi.yaml`, written by hand and embedded. A test reads it with `goccy/go-yaml` and compares addresses and
  methods with the router, in both directions. A public OpenAPI linter runs by hand once, from Docker.
- **Server address**: `https://links.example.com`, which the README says to replace.
- **Alternatives considered**: generating it from code, which needs a framework or many annotations.

## Showing the key once

- **Decision**: the answer to the form shows the key directly, without a redirect, like the set-password link in 001. Penny stores no copy to
  show later. The page is never cached.
- **Known limit**: if the person reloads and confirms sending the form again, a second key is made. It appears in the list and can be
  revoked.
