# Releasing a version

These steps are for the maintainer. Pushing a merge into `main` deploys, so nobody else does it, and no tool does it by itself.

The examples are for `v1.0.0`. Put your version in its place. The [README](../README.md#versions) says which number is next. Never move or
reuse a tag that was pushed: a mistake gets a new version.

## Before

1. **Prepare your own server** if the version needs it. For 1.0.0, do everything under
   [Before updating to 1.0.0](deployment.md#before-updating-to-100) while the older version is still running. The push in step 9 deploys, and
   with settings that it does not know, the new version refuses to start.
2. **Back up your own server** as in steps 3 and 5 of [Updating](deployment.md#updating): give the backup a name of its own, and note the commit
   that is running.
3. **Finish the changelog**, on a branch that is then merged into `dev`: in `CHANGELOG.md`, put the date in place of "not released yet".
4. **Run every check** under [Before merging](../README.md#before-merging) again on `dev`, with the two for known weaknesses, because new ones
   become known every day.
5. **Push `dev`**, and see on GitHub, under "Actions", that all checks passed for its newest commit:

   ```sh
   git push origin dev
   ```

6. **Only the first time**: turn on private reports on GitHub, under "Settings", "Advanced Security", "Private vulnerability reporting".
   `SECURITY.md` sends people there.

## Release

7. **Merge and tag** on your computer:

   ```sh
   git switch main
   git pull --ff-only
   git merge --no-ff dev -m "Release 1.0.0"
   git tag -a v1.0.0 -m "Penny 1.0.0"
   ```

8. **Check that the tag has the files that you checked.** This shows nothing if they are the same:

   ```sh
   git diff dev v1.0.0
   ```

   If it shows something, stop here. Nothing is public yet.
9. **Push both.** This deploys, if your server follows `main`:

   ```sh
   git push origin main v1.0.0
   ```

   The weekly check for new weaknesses runs only from `main`. See under "Actions" from time to time that it still does: GitHub can switch it
   off after about 60 days without activity.

10. **Look at your server**: open a short link, log in, and [look for warnings](deployment.md#check-that-it-works). If something is wrong, follow
    [Going back](deployment.md#going-back).
11. **Publish it**: on GitHub, under "Releases", choose "Draft a new release" and the tag `v1.0.0`. Use the version as the title, and the part of
    `CHANGELOG.md` about it as the text. Its links are relative, so put the address of the repository in front of them. Attach no files: GitHub
    adds the source code itself.
