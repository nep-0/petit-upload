package main

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

var paper = ui.Hex("#f7f4ee")
var ink = ui.Hex("#302920")
var muted = ui.Hex("#62584b")
var rule = ui.Hex("#ddd4c7")

func uploadTheme(c *ui.Context) {
	theme := *ui.LightTheme()
	theme.Background, theme.Surface, theme.Border = paper, ui.Hex("#fffdf9"), rule
	theme.Text, theme.TextMuted = ink, muted
	theme.Accent, theme.AccentHover, theme.AccentPressed = ui.Hex("#366251"), ui.Hex("#2d5545"), ui.Hex("#26483b")
	theme.AccentText, theme.Focus = ui.Hex("#ffffff"), ui.Hex("#366251")
	theme.InactiveAccent = theme.Accent
	c.SetTheme(&theme)
}

func (a *desktopApp) view(ctx context.Context, c *ui.Context) {
	uploadTheme(c)
	ui.Column(c).Fill().Background(paper).Children(func() {
		ui.Row(c).FillWidth().Padding(12, 22).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "Petit Upload").FontSize(21).Bold().Grow(1)
			for _, page := range []string{"Browse", "Contribute", "Planet tenders"} {
				button := ui.Button
				if a.page == page {
					button = ui.PrimaryButton
				}
				button(c, a.lang.text(page)).OnClick(func() { a.showPage(page) })
			}
			a.languagePicker(c)
		})
		ui.Scroll(c).Fill().Key(a.page).Children(func() {
			ui.Column(c).FillWidth().Padding(18, 22, 24).Gap(14).Children(func() {
				switch a.page {
				case "Browse":
					a.browseView(ctx, c)
				case "Contribute":
					a.contributeView(ctx, c)
				case "Planet tenders":
					a.playersView(c)
				}
			})
		})
		if a.status != "" {
			ui.Box(c).FillWidth().Padding(10, 22).Background(ui.Hex("#eee8dc")).Children(func() { ui.Text(c, a.status).TextColor(ink) })
		}
	})
	a.welcomeView(c)
}

func (a *desktopApp) welcomeView(c *ui.Context) {
	if ui.Modal(c, &a.showWelcome, func() {
		ui.Column(c).Width(464).Gap(16).Children(func() {
			ui.Column(c).Gap(4).Children(func() {
				ui.Text(c, a.lang.text("Welcome to Petit Upload")).FontSize(24).Bold()
				ui.Text(c, a.lang.text("A companion for Glenn’s Goods in Petit Planet.")).TextColor(muted)
			})
			for _, feature := range [...]struct{ title, description string }{
				{"Browse", "Search community listings and see item thumbnails."},
				{"Contribute", "Capture or import screenshots, read item names on-device, and review your draft before publishing."},
				{"Planet tenders", "Keep nicknames, UIDs, and Star Codes on this PC."},
			} {
				ui.Column(c).Gap(3).Children(func() {
					ui.Text(c, a.lang.text(feature.title)).Bold()
					ui.Text(c, a.lang.text(feature.description)).TextColor(muted)
				})
			}
			ui.Link(c, a.lang.text("View on GitHub"), "https://github.com/nep-0/petit-upload").Underline()
			ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				ui.Checkbox(c, &a.hideWelcome, a.lang.text("Don’t show again"))
				ui.PrimaryButton(c, a.lang.text("Continue to Browse")).OnClick(func() {
					a.showWelcome = false
					a.saveWelcomePreference()
				})
			})
		})
	}).Dismissed() {
		a.saveWelcomePreference()
	}
}

func (a *desktopApp) saveWelcomePreference() {
	if a.hideWelcome {
		a.book.HideWelcome = true
		if !a.saved() {
			a.book.HideWelcome = false
		}
	}
}

func (a *desktopApp) languagePicker(c *ui.Context) {
	options := []string{a.lang.text("System language"), "English", "简体中文"}
	languages := [...]uiLanguage{"", english, simplifiedChinese}
	selected := options[0]
	for i, lang := range languages {
		if lang == a.chosenLanguage {
			selected = options[i]
			break
		}
	}
	ui.Select(c, &selected, options).Width(146).Label(a.lang.text("App language")).OnChange(func() {
		if i := slices.Index(options, selected); i >= 0 {
			a.chooseLanguage(languages[i])
		}
	})
}

func (a *desktopApp) browseView(ctx context.Context, c *ui.Context) {
	ui.Text(c, a.lang.text("Today at Glenn’s Goods")).FontSize(27).Bold()
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.TextInput(c, &a.query).Label(a.lang.text("Search listings")).Placeholder(a.lang.text("Item name, nickname, UID or Star Code")).Grow(1).OnSubmit(func() { a.search(ctx, false) })
		ui.PrimaryButton(c, a.lang.text("Search")).Disabled(a.searching).OnClick(func() { a.search(ctx, false) })
		ui.Button(c, a.lang.text("Open site")).OnClick(a.openSite)
	})
	status := a.searchStatus
	if status == "" {
		status = a.lang.text("Search the community shop. Listings reset at 06:00 UTC+8.")
	}
	if !a.searching && len(a.listings) == 0 && !a.listDay.IsZero() && a.cursor == "" {
		status = a.lang.text("No matching listings today.")
	}
	ui.Text(c, status).TextColor(muted)
	for _, row := range a.listings {
		ui.Row(c).FillWidth().Padding(8, 0).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Width(36).Height(36).Shrink(0).Children(func() {
				if thumb := a.thumbnails[row.Name]; thumb != nil {
					ui.Image(c, thumb).Width(36).Height(36).Fit(ui.Contain).Tooltip(row.Name)
				}
			})
			ui.Column(c).Grow(1).Gap(3).Children(func() {
				ui.Text(c, row.Name).FontSize(16).Bold()
				info := player{Nickname: row.Nickname, UID: row.UID, StarCode: row.StarCode}
				label := info.label(a.lang)
				if row.UID != "" && label != row.UID {
					label += " · UID " + row.UID
				}
				if row.StarCode != "" && label != row.StarCode {
					label += " · " + row.StarCode
				}
				if row.CatalogPrice != nil {
					label += a.lang.format(" · Catalog price %d", *row.CatalogPrice)
				}
				ui.Text(c, label).TextColor(muted).FontSize(13)
			})
			if row.UID != "" {
				ui.Button(c, a.lang.text("Copy UID")).OnClick(func() { a.copyText(row.UID, "UID copied.") })
			}
			if row.StarCode != "" {
				ui.Button(c, a.lang.text("Copy Star Code")).OnClick(func() { a.copyText(row.StarCode, "Star Code copied.") })
			}
			if row.UID != "" || row.StarCode != "" {
				ui.Button(c, a.lang.text("Save Planet tender")).Disabled(a.scanning || a.publishing).OnClick(func() {
					p := player{UID: row.UID, StarCode: row.StarCode, Nickname: row.Nickname}
					a.editKey = ""
					if saved, exists := a.book.Players[p.key()]; exists {
						a.playerEdit, a.editKey = saved, p.key()
					} else {
						a.playerEdit = p
					}
					a.showPage("Planet tenders")
				})
			}
		})
	}
	if a.cursor != "" {
		ui.Button(c, a.lang.text("Load more")).Disabled(a.searching).OnClick(func() { a.search(ctx, true) })
	}
}

func (a *desktopApp) playerKeys() []string {
	keys := make([]string, 0, len(a.book.Players))
	for key := range a.book.Players {
		keys = append(keys, key)
	}
	slices.SortFunc(keys, func(x, y string) int {
		if d := strings.Compare(a.book.Players[x].label(a.lang), a.book.Players[y].label(a.lang)); d != 0 {
			return d
		}
		return strings.Compare(x, y)
	})
	return keys
}

func (a *desktopApp) playersView(c *ui.Context) {
	busy := a.scanning || a.publishing
	ui.Text(c, a.lang.text("Saved Planet tenders")).FontSize(27).Bold()
	ui.Text(c, a.lang.text("These identities stay on this PC until you choose to publish or copy them.")).TextColor(muted)
	for _, key := range a.playerKeys() {
		p := a.book.Players[key]
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Children(func() {
				ui.Text(c, p.label(a.lang)).Bold()
				ui.Text(c, strings.Trim(strings.Join([]string{p.UID, p.StarCode}, "  "), " ")).TextColor(muted)
			})
			if p.UID != "" {
				ui.Button(c, a.lang.text("Copy UID")).OnClick(func() { a.copyText(p.UID, "UID copied.") })
			}
			if p.StarCode != "" {
				ui.Button(c, a.lang.text("Copy Star Code")).OnClick(func() { a.copyText(p.StarCode, "Star Code copied.") })
			}
			ui.Button(c, a.lang.text("Edit")).Disabled(busy).OnClick(func() { a.editKey, a.playerEdit = key, p; a.window.Invalidate() })
			ui.Button(c, a.lang.text("Select for draft")).Disabled(busy).OnClick(func() { a.chooseOwner(key) })
		})
	}
	label := a.lang.text("Add a Planet tender")
	if a.editKey != "" {
		label = a.lang.text("Edit Planet tender")
	}
	ui.Text(c, label).FontSize(19).Bold()
	ui.Row(c).FillWidth().Gap(10).Children(func() {
		field := func(label string, value *string) {
			ui.Column(c).Grow(1).Gap(5).Children(func() {
				ui.Text(c, label).Bold()
				input := ui.TextInput(c, value).FillWidth().Label(label).Disabled(busy)
				if value == &a.playerEdit.StarCode && a.focusStarCode && !busy {
					input.Focus()
					a.focusStarCode = false
				}
			})
		}
		field(a.lang.text("Nickname"), &a.playerEdit.Nickname)
		field("UID", &a.playerEdit.UID)
		field(a.lang.text("Star Code"), &a.playerEdit.StarCode)
	})
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Checkbox(c, &a.playerEdit.Mine, a.lang.text("My planet")).Disabled(busy)
		ui.PrimaryButton(c, a.lang.text("Save Planet tender")).Disabled(busy).OnClick(a.savePlayer)
		if a.editKey != "" {
			ui.Button(c, a.lang.text("Cancel edit")).OnClick(func() { a.editKey, a.playerEdit = "", player{}; a.window.Invalidate() })
			ui.Button(c, a.lang.text("Remove Planet tender")).Disabled(busy).OnClick(a.removePlayer)
		}
	})
}

func (a *desktopApp) chooseOwner(key string) {
	if a.scanning || a.publishing {
		return
	}
	a.owner, a.captureStatus = key, a.lang.text("Ready to capture")
	a.recentItems = a.recentItems[:0]
	a.showPage("Contribute")
}

func (a *desktopApp) savePlayer() {
	p, err := normalizePlayer(a.playerEdit)
	if err != nil {
		a.setStatus(a.lang.errorText(err))
		return
	}
	key := p.key()
	if _, exists := a.book.Players[key]; exists && key != a.editKey {
		a.setStatus(a.lang.text("This Planet tender is already saved. Select Edit to change the entry."))
		return
	}
	if a.editKey != "" && a.editKey != key {
		if d := a.book.Drafts[a.editKey]; d != nil && len(d.Rows) != 0 {
			a.setStatus(a.lang.text("Finish or clear this Planet tender’s draft before changing their identity."))
			return
		}
		delete(a.book.Players, a.editKey)
		delete(a.book.Drafts, a.editKey)
		if a.owner == a.editKey {
			a.owner = ""
		}
	}
	a.book.Players[key] = p
	a.editKey, a.playerEdit = "", player{}
	if a.saved() {
		a.setStatus(a.lang.format("Saved %s.", p.label(a.lang)))
	}
}

func (a *desktopApp) removePlayer() {
	key := a.editKey
	if d := a.book.Drafts[key]; d != nil && len(d.Rows) > 0 {
		a.setStatus(a.lang.text("Finish or clear this Planet tender’s draft before removing them."))
		return
	}
	if !a.confirm("Remove Planet tender?", a.book.Players[key].label(a.lang), "Remove") {
		return
	}
	delete(a.book.Players, key)
	delete(a.book.Drafts, key)
	if a.owner == key {
		a.owner = ""
	}
	a.editKey, a.playerEdit = "", player{}
	if a.saved() {
		a.setStatus(a.lang.text("Planet tender removed."))
	}
}

func (a *desktopApp) confirm(title, detail, action string) bool {
	result, err := mygo.Dialog.Message(mygo.MessageOptions{Parent: a.window, Type: mygo.MessageQuestion, Title: a.lang.text(title), Message: a.lang.text(title), Detail: detail, Buttons: []string{a.lang.text("Cancel"), a.lang.text(action)}})
	if err != nil {
		a.setStatus(a.lang.errorText(err))
	}
	return !a.closed && err == nil && result.Button == 1
}

func (a *desktopApp) contributeView(ctx context.Context, c *ui.Context) {
	ui.Text(c, a.lang.text("Review a shop draft")).FontSize(27).Bold()
	ui.Text(c, a.lang.text("Choose the shop’s Planet tender before capturing. The app doesn’t use the UID shown in-game.")).TextColor(muted)
	busy := a.scanning || a.publishing
	ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
		for _, key := range a.playerKeys() {
			button := ui.Button
			if key == a.owner {
				button = ui.PrimaryButton
			}
			button(c, a.book.Players[key].label(a.lang)).Disabled(busy).OnClick(func() { a.chooseOwner(key) })
		}
		ui.Button(c, a.lang.text("Manage Planet tenders")).OnClick(func() { a.showPage("Planet tenders") })
	})
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, a.lang.text("Capture shortcut")).Bold()
		ui.TextInput(c, &a.shortcutInput).Width(180).Label(a.lang.text("Capture shortcut")).OnSubmit(a.saveShortcut)
		ui.Button(c, a.lang.text("Save shortcut")).OnClick(a.saveShortcut)
		ui.Button(c, a.lang.text("Reset shortcut")).OnClick(func() {
			a.shortcutInput = defaultCaptureShortcut
			a.saveShortcut()
		})
	})
	if a.shortcutError != nil {
		detail := a.lang.format("%s unavailable: %v", a.book.CaptureShortcut, a.shortcutError)
		ui.Text(c, a.lang.format("%s. Use the overlay button or choose a different shortcut.", detail)).TextColor(muted)
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Checkbox(c, &a.book.Overlay, a.lang.text("Show capture overlay")).OnChange(func() { a.saved(); a.updateOverlay(); a.window.Invalidate() })
		if a.book.Overlay {
			label := a.lang.text("Move overlay right")
			if a.book.OverlaySide == 1 {
				label = a.lang.text("Move overlay left")
			}
			ui.Button(c, label).OnClick(func() {
				a.book.OverlaySide = 1 - a.book.OverlaySide
				a.saved()
				a.updateOverlay()
				a.window.Invalidate()
			})
		}
	})
	if a.owner == "" {
		ui.Text(c, a.lang.text("Select a saved Planet tender or add your own planet in Planet tenders.")).TextColor(muted)
		return
	}
	owner := a.book.Players[a.owner]
	identity := owner.UID
	if identity == "" {
		identity = owner.StarCode
	}
	ui.Text(c, a.lang.format("Planet tender: %s · %s", owner.label(a.lang), identity)).Bold()
	if !validShopStarCode(owner.StarCode) {
		message := "The site requires an eight-character Star Code containing at least one letter."
		if owner.StarCode == "" {
			message = "Set this Planet tender’s Star Code before publishing."
		}
		ui.Row(c).FillWidth().Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
			ui.Text(c, a.lang.text(message)).TextColor(ui.Hex("#8b3025"))
			ui.Button(c, a.lang.text("Edit Star Code")).Disabled(busy).OnClick(func() {
				a.editKey, a.playerEdit = a.owner, owner
				a.focusStarCode = true
				a.showPage("Planet tenders")
			})
		})
	}
	ui.Row(c).Gap(8).Wrap().Children(func() {
		ui.PrimaryButton(c, a.lang.text("Import screenshots")).Disabled(busy).OnClick(a.importImages)
		ui.Button(c, a.lang.text("Paste image")).Disabled(busy).OnClick(a.pasteImage)
		ui.Button(c, a.lang.text("Add item manually")).Disabled(busy).OnClick(func() {
			d := a.ownerDraft(a.owner)
			d.Rows = append(d.Rows, &draftRow{})
			if d.CapturedAt.IsZero() {
				d.CapturedAt = time.Now()
			}
			a.window.Invalidate()
		})
	})
	d := a.currentDraft()
	if d == nil || len(d.Rows) == 0 {
		ui.Text(c, a.lang.text("No items in this draft yet.")).TextColor(muted)
		return
	}
	rejectedCount := 0
	for _, row := range d.Rows {
		if row.Rejection != "" {
			rejectedCount++
		}
	}
	if rejectedCount > 0 {
		message := a.lang.format("Publish failed. Review %d item names.", rejectedCount)
		if rejectedCount == 1 {
			message = a.lang.text("Publish failed. Review one item name.")
		}
		ui.Text(c, message).TextColor(ui.Hex("#8b3025")).Bold()
	}
	if d.CapturedAt.Before(shopDay(time.Now())) {
		ui.Text(c, a.lang.text("This draft predates the shop reset. Check availability before posting.")).Bold()
	}
	for i, row := range d.Rows {
		item := ui.Column(c).Key(row).FillWidth().Gap(4)
		if row == a.firstRejectedRow {
			item.ScrollIntoView(ui.ScrollIntoViewOptions{Block: ui.ScrollCenter})
			a.firstRejectedRow = nil
		}
		item.Children(func() {
			updateName := func() {
				row.Suggestion = ""
				row.Alternatives = nil
				row.Rejection = ""
				a.saved()
				a.window.Invalidate()
			}
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				if crop := a.crops[row]; crop != nil {
					ui.Image(c, crop).Width(150).Height(32).Fit(ui.Contain)
				}
				ui.TextInput(c, &row.Name).Label(a.lang.format("Item %d", i+1)).Placeholder(a.lang.text("Enter item name")).Grow(1).Disabled(busy).OnChange(updateName)
				if row.Suggestion != "" {
					ui.Button(c, a.lang.format("Use %s", row.Suggestion)).Disabled(busy).OnClick(func() {
						row.Name = row.Suggestion
						updateName()
					})
				} else if row.Scanned && row.Confidence < .95 && len(row.Alternatives) == 0 {
					ui.Text(c, a.lang.text("Check name")).TextColor(muted)
				}
				ui.Button(c, a.lang.text("Remove")).Disabled(busy).OnClick(func() {
					d.Rows = slices.Delete(d.Rows, i, i+1)
					delete(a.crops, row)
					if len(d.Rows) == 0 {
						a.clearDraft(a.owner)
					}
					a.saved()
					a.window.Invalidate()
				})
			})
			if len(row.Alternatives) > 0 {
				ui.Row(c).Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
					ui.Text(c, a.lang.text("Check gift box number")).TextColor(muted)
					for _, name := range row.Alternatives {
						ui.Button(c, a.lang.format("Use %s", name)).Disabled(busy).OnClick(func() {
							row.Name = name
							updateName()
						})
					}
				})
			}
			if row.Rejection != "" {
				ui.Text(c, a.lang.text(row.Rejection)).TextColor(ui.Hex("#8b3025"))
			}
		})
	}
	if d.unconfirmed {
		ui.Row(c).FillWidth().Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
			ui.Text(c, a.lang.text("Couldn’t confirm publication. Check the shop site before trying again.")).TextColor(ui.Hex("#8b3025"))
			ui.Button(c, a.lang.text("Open shop site")).OnClick(a.openSite)
		})
	}
	ui.Row(c).Gap(8).Wrap().Children(func() {
		ui.PrimaryButton(c, a.lang.text("Publish to site…")).Disabled(busy).OnClick(func() { a.publish(ctx) })
		ui.Button(c, a.lang.text("Copy item names")).Disabled(busy).OnClick(func() {
			names, err := draftNames(d)
			if err != nil {
				a.setStatus(a.lang.errorText(err))
				return
			}
			a.copyText(strings.Join(names, "\r\n"), "Item names copied. Paste them into the first item field on the shop site.")
		})
		if owner.UID != "" {
			ui.Button(c, a.lang.text("Copy Planet tender UID")).OnClick(func() { a.copyText(owner.UID, "Planet tender UID copied.") })
		}
		if !d.unconfirmed {
			ui.Button(c, a.lang.text("Open shop site")).OnClick(a.openSite)
		}
		ui.Button(c, a.lang.text("Clear draft…")).Disabled(busy).OnClick(func() {
			key := a.owner
			if a.confirm("Clear this shop draft?", owner.label(a.lang), "Clear") && !a.scanning && !a.publishing {
				a.clearDraft(key)
				a.saved()
				a.window.Invalidate()
			}
		})
	})
}

const (
	overlayBaseHeight = 108
	overlayRowHeight  = 28
)

func overlayColumns(width int) int {
	if width < 340 {
		return 1
	}
	return 2
}

func overlayHeight(width, count int) int {
	if count == 0 {
		return overlayBaseHeight
	}
	columns := overlayColumns(width)
	rows := (count + columns - 1) / columns
	// The list adds a second gap between the header and the capture controls.
	return overlayBaseHeight + 12 + min(rows, 6)*overlayRowHeight
}

func (a *desktopApp) overlayView(c *ui.Context) {
	uploadTheme(c)
	owner := a.lang.text("Select a Planet tender")
	if a.owner != "" {
		owner = a.book.Players[a.owner].label(a.lang)
	}
	status := a.captureStatus
	if status == "" {
		status = a.lang.text("Ready to capture")
	}
	shortcut := a.registeredShortcut
	if shortcut == "" {
		shortcut = a.lang.text("Shortcut unavailable")
	}
	width, _ := c.Size()
	columns := overlayColumns(int(width))
	ui.Column(c).Fill().Padding(12, 14).Gap(8).Background(paper).Border(1, rule).Radius(8).Children(func() {
		ui.Column(c).FillWidth().Gap(2).Children(func() {
			ui.Text(c, status).FontSize(16).Bold().SingleLine()
			ui.Text(c, owner).FontSize(12).TextColor(muted).SingleLine()
		})
		if len(a.recentItems) > 0 {
			ui.Scroll(c).Key(a.captureBatch).FillWidth().Grow(1).ScrollbarAxes(false, true).KeepScrollbars(true).Children(func() {
				ui.Column(c).FillWidth().Padding(0, 10, 0, 0).Children(func() {
					for names := range slices.Chunk(a.recentItems, columns) {
						ui.Row(c).FillWidth().Height(overlayRowHeight).Gap(8).AlignItems(ui.Center).Children(func() {
							for _, name := range names {
								if name == "" {
									name = a.lang.text("Unreadable item")
								}
								ui.Text(c, name).Width(0).Grow(1).Padding(0, 6).SingleLine().Ellipsis("…").Tooltip(name)
							}
							if len(names) < columns {
								ui.Box(c).Width(0).Grow(1)
							}
						})
					}
				})
			})
		}
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			ui.PrimaryButton(c, a.lang.text("Capture")).Disabled(a.owner == "" || a.scanning || a.publishing).OnClick(a.capture)
			ui.Text(c, shortcut).FontSize(12).TextColor(muted).SingleLine()
		})
	})
}
