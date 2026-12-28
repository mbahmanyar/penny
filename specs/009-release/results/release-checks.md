# Release checks

Each success and acceptance criterion of [docs/prd.md](../../../docs/prd.md), with its result.

- **Date**: 2026-12-27
- **Tried by hand**: at commit `702a016`, in a trial Penny started from a fresh clone. Later commits change documents only
- **Result**: every criterion passed

## Success criteria

| Criterion | Result | How |
| --- | --- | --- |
| 95% of redirects under 20 ms at 100 per second, on the size of a small server | Passed: 1.9 ms | [Load test](load-test.md) |
| Under 0.1% of clicks lost | Passed: 0 of 60,000 | [Load test](load-test.md) |
| Fresh clone to running app in under 10 minutes | Passed: 2 minutes 25 seconds to the first working link | By the README alone, run by a script, with an empty build cache at commit `9c8e0d6`. Reading and typing come on top |
| Redirect rules, permissions, login and click counting are covered by tests, and all checks pass before a merge | Passed | Tests below, and all commands under "Before merging" in the README |

## Acceptance criteria

All of them were also tried by hand, except where the last column says otherwise.

| Criterion | Result | Tests | By hand |
| --- | --- | --- | --- |
| `/setup` without the right token creates nothing; afterwards it returns 404 | Passed | `TestSetupNeedsTheToken`, `TestSetupSignsInAndThenCloses` | Wrong token refused, then 404 |
| A user cannot see, edit or get stats for another user's link. An admin can see it, get its stats and switch it off or on in the dashboard, but not edit or delete it | Passed | `TestOtherPeoplesLinksLookUnknown`, `TestFiguresOfOtherPeoplesLinksLookUnknown`, `TestFiguresAndQRCodesOfOtherPeoplesLinks`, `TestAdminSeesEveryLink`, `TestAdminHoldsALink` | A user gets 404; an admin sees the link and gets 403 for editing it. The rest by the tests |
| An admin's API key cannot read another user's link | Passed | `TestAdminsListOnlyTheirOwnLinksWithAKey`, `TestFiguresAndQRCodesOfOtherPeoplesLinks` | 404 |
| Removing a user moves their links to the admin, and they still redirect | Passed | `TestLinksOutliveTheirOwner`, `TestAdminsListOnlyTheirOwnLinksWithAKey` | The link still leads to its destination |
| The last active admin cannot be removed, deactivated or demoted | Passed | `TestLastActiveAdminIsProtected`, `TestSimultaneousChangesLeaveAnAdmin` | Removal refused. The rest by the tests |
| A deleted link's slug cannot be used again | Passed | `TestTakenSlugs` | Refused, also after a restore |
| `/AbC` and `/abc` open the same link | Passed | `TestShortLinks` | Same destination |
| A destination keeps its query and `#fragment` after UTM fields are added | Passed | `TestFinal` | `?size=m&utm_source=news#new` |
| A forged `CF-Connecting-IP` from an untrusted address is ignored | Passed | `TestVisitorAddress`, `TestForgedHeaderDoesNotAvoidTheLimit` | With `PROXY_PROVIDER=cloudflare`, six failed logins with six forged addresses still reach the limit |

## Other trials

| What | Result |
| --- | --- |
| Restore, update and way back | [restore-test.md](restore-test.md) |
| Security | [security-review.md](security-review.md) |
| nginx example of the guide with a self-made certificate | HTTPS works, HTTP leads to it, the login cookie is `Secure`, visitors are told apart, a forged header does not help, and no visitor address is in a log. nginx ran in a container beside Penny, so `proxy_pass` named `app` in place of `127.0.0.1` |
| Commands of the README and the guide | All work, except those listed below, which could not be tried |
| CI on a branch for trying | A failing test and a lint error were shown as failed, a correct state as passed, each in about 2 minutes |
| A secret in the history | Found by the same command and version that CI uses, on this computer with a made-up key, also after the file was deleted. Not pushed to GitHub |
| Release steps | Followed up to the tag in a throwaway clone without a remote. The tag had the same files as the checked commit |

## Only the maintainer can check

- **Before the release**: change the settings of the running server first, see "Before updating to 1.0.0" in `docs/deployment.md`
- CI on the final commits, after the push, and the weekly run once the workflow is on `main`
- A phone and a printed QR code
- A real CDN, a real hosting panel, and an email from cron
- `certbot`, `systemctl` and `adduser` on a real server, and copying the certificate from the older HTTPS proxy
- The dashboard in real browsers, and a spreadsheet program opening the CSV files
- The connector on a Mac, and inside an AI assistant. It was built for macOS, Windows and Linux, and answered on Windows
- Turning on private reporting at GitHub, and the release itself
