# Petit Upload

A Windows desktop companion for Glenn’s Goods in [Petit Planet](https://petitplanet.hoyoverse.com/). Browse and search player-contributed listings from [Starlight Station (星光小站)](https://xbgd.sanha2333.cn/trade/shop), or use on-device OCR to turn a shop screenshot into a draft you can review and publish.

## Install

Download `PetitUpload-win-x64.zip` from [GitHub Releases](../../releases), extract the entire archive, and run `PetitUpload.exe`. Keep the `.ocr-assets` folder next to the executable. The language menu in the top-right corner offers **System language**, **English**, and **简体中文**. Your choice is remembered.

## Capture and publish

1. In **Players**, save the shop owner’s UID, nickname, or Star Code. Select **Use as owner** to start a draft for that player. Publishing requires the owner’s nine-digit UID; the app does not use the UID shown in the game HUD as the shop owner.
2. In **Contribute**, enable **Show capture overlay** if you want to click **Capture** in-game. The overlay only appears on this tab while Petit Planet is in the foreground. Keep the game visible in windowed or borderless mode. The default capture shortcut is **Ctrl+Shift+F10**; change it in **Contribute**. You can also import PNG or JPEG screenshots or paste an image.
3. Scroll the shop and capture again to add more items. Previously recognized item names are skipped. Review the draft and correct any OCR mistakes, then choose **Publish to site…** and confirm.

OCR runs locally; publishing sends the reviewed item names and shop owner information to the site, not your screenshots. Saved players and drafts are stored in `%APPDATA%\Petit Upload\players.json` by default. Back up that file to keep your data, or launch with `-data <folder>` to choose another location.

## Build and release

On Windows x64 with Go 1.27.4 or later, run:

```powershell
.\build-windows.ps1
```

The script downloads and verifies the OCR assets and assembles the app in `dist\PetitUpload-win-x64`. Pushing a version tag such as `v0.1.0` runs the [release workflow](.github/workflows/release.yml), which builds and publishes the ZIP on GitHub.
