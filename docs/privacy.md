---
title: Privacy Policy
---

Last updated: 2 January 2027

zlftr runs on a computer or server chosen by the person who installs it (the operator). The authors of zlftr do not receive your data, and zlftr contains no advertising or tracking.

## What zlftr stores

On the operator's own machine:

- **Account details:** the account ID and display name of each account you connect, and the permissions you granted.
- **Login tokens:** the access and refresh tokens issued by TikTok, Google or Meta, encrypted with AES-256-GCM. zlftr never sees your password for those platforms.
- **Your posts:** videos, titles, captions, hashtags, schedules and publishing logs.
- **Results:** the link, views, likes, comments and shares of posts published with zlftr.

zlftr also shows the statistics and recent videos of connected YouTube channels. These are read from YouTube when you open the page and are not stored.

## How it is used

Only to publish the videos you choose to the accounts you choose, and to show you the results. It is not sold or used for advertising.

## Who it is shared with

- **The platforms you publish to.** They receive the video, its text and its settings.
- **Cloudflare R2**, only if the operator sets it up. Videos are held there temporarily so that a platform can download them.
- **Telegram or a webhook**, only if the operator sets one up. It receives the post title, platform, status, link and error message.

## How long it is kept

- Video files are deleted after every selected account has published them. Files of failed posts are kept for 7 days so that you can retry. Videos that were never posted stay until you delete them.
- Disconnecting an account deletes its stored tokens, publishing logs and results.
- Deleting a post deletes its text, schedule, logs and results from zlftr. Videos already live on a platform stay there until you remove them on that platform.

## Removing access

Disconnect the account in zlftr, and revoke access on the platform: in TikTok under the apps and services permissions in settings, or for Google on the [third-party connections page](https://myaccount.google.com/connections).

zlftr uses YouTube API Services. Google's handling of your data is described in the [Google Privacy Policy](https://policies.google.com/privacy).

## Contact

[Open an issue on GitHub](https://github.com/nannndev/zlftr/issues).
