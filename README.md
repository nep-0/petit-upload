# Petit Upload

A Windows desktop companion for Glenn’s Goods in [Petit Planet](https://petitplanet.hoyoverse.com/). Browse and search listings shared by Planet tenders on [Starlight Station (星光小站)](https://xbgd.sanha2333.cn/trade/shop), or use on-device OCR to turn a shop screenshot into a draft you can review and publish.

## Install

Download `PetitUpload-win-x64.zip` from [GitHub Releases](../../releases), extract the entire archive, and run `PetitUpload.exe`. Keep the `.ocr-assets` folder next to the executable. The language menu in the top-right corner offers **System language**, **English**, and **简体中文**. Your choice is remembered.

The startup welcome shows the app’s features and links to GitHub. Select **Don’t show again** (**不再提醒**) before dismissing it to skip it on future launches.

## Browse

Browse loads thumbnails from the [Petit Planet BWIKI](https://wiki.biligame.com/xbgd/) using [MaaPetit’s image index](https://github.com/architect9331/MaaPetit/blob/HEAD/client/src/data/aggregatorWikiIcons.json) (AGPL-3.0-only). The executable embeds a fallback snapshot of the index; its source JSON and license are in `catalog-data/`. At startup and daily while open, the app checks MaaPetit’s default branch in the background if its last successful download is at least 24 hours old. It keeps the last usable index if GitHub is unavailable. The refreshed index and downloaded thumbnails are stored in `item-thumbnails` alongside `players.json`. Image requests use catalog paths, not Planet tender details or screenshots. Game artwork belongs to its respective rights holders and is not included in the release ZIP.

Browse shows a thumbnail when the listing name exactly matches an entry in the image index.

## Capture and publish

1. In **Planet tenders**, save the UID, nickname, or Star Code of the Planet tender whose shop you’re listing. Choose **Select for draft** to start their draft. Publishing requires that Planet tender’s nine-digit UID; the app does not use the UID shown in the game HUD.
2. In **Contribute**, enable **Show capture overlay** if you want to click **Capture** in-game. The overlay only appears on this tab while Petit Planet is in the foreground. Keep the game visible in windowed or borderless mode. The default capture shortcut is **Ctrl+Shift+F10**; change it in **Contribute**. You can also import PNG or JPEG screenshots or paste an image.
3. Scroll the shop and capture again to add more items. Previously recognized item names are skipped. Review the draft and correct any OCR mistakes, then choose **Publish to site…** and confirm.

Publishing requires an eight-character Star Code made up of letters and digits, with at least one letter. If the site rejects any item names, Contribute marks their rows and keeps the draft so you can correct or remove them. If the app cannot confirm publication, check the shop site before retrying.

Screenshot review uses the local catalog to clean up punctuation and suggest character corrections. For numbered 创想礼盒, it fixes the separator when the numeral is clear, including for new gift-box families. When the numeral is unreadable, it offers variants known to the app. Suggestions need a click to apply. OCR and catalog matching work offline.

OCR runs locally; publishing sends the reviewed item names and Planet tender information to the site, not your screenshots. Saved Planet tenders and drafts are stored in `%APPDATA%\Petit Upload\players.json` by default. Back up that file to keep your data, or launch with `-data <folder>` to choose another location.

## Build and release

On Windows x64 with Go 1.27.4 or later, run:

```powershell
.\build-windows.ps1
```

The script downloads and verifies the OCR assets and assembles the app in `dist\PetitUpload-win-x64`. Pushing a version tag such as `v0.1.0` runs the [release workflow](.github/workflows/release.yml), which builds and publishes the ZIP on GitHub.
