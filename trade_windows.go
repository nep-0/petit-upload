package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"image"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (a *desktopApp) search(ctx context.Context, next bool) {
	if a.searching {
		return
	}
	query, cursor := strings.TrimSpace(a.query), ""
	if next {
		query, cursor = a.lastQuery, a.cursor
	}
	if !next && !a.fetchedAt.IsZero() && query == a.lastQuery && a.listDay.Equal(shopDay(time.Now())) && time.Since(a.fetchedAt) < 8*time.Second {
		return
	}
	a.searching = true
	a.searchStatus = a.lang.text("Loading listings…")
	a.window.Invalidate()
	a.workers.Go(func() {
		page, err := a.site.search(ctx, query, cursor)
		mygo.RunOnMain(func() {
			if a.closed {
				return
			}
			a.searching = false
			if err != nil {
				a.searchStatus = a.lang.format("Could not load listings: %s", a.lang.errorText(err))
			} else {
				if next && a.listDay.Equal(shopDay(time.Now())) {
					a.listings = append(a.listings, page.Listings...)
				} else {
					a.listings = page.Listings
					a.clearThumbnails()
				}
				a.lastQuery, a.cursor = query, page.NextCursor
				a.fetchedAt = time.Now()
				a.listDay = shopDay(a.fetchedAt)
				a.searchStatus = a.lang.format("%d results · refreshed %s", len(a.listings), a.fetchedAt.Format("15:04"))
				a.loadThumbnails(ctx)
			}
			a.window.Invalidate()
		})
	})
}

func (a *desktopApp) clearThumbnails() {
	if a.stopThumbnails != nil {
		a.stopThumbnails()
		a.stopThumbnails = nil
	}
	a.thumbnails = nil
}

func (a *desktopApp) loadThumbnails(ctx context.Context) {
	if a.thumbnails == nil {
		a.thumbnails = make(map[string]*ui.Bitmap)
	}
	if len(a.listings) == 0 {
		return
	}
	var pending []string
	seen := make(map[string]bool)
	for _, row := range a.listings {
		if a.thumbnails[row.Name] == nil && !seen[row.Name] {
			pending = append(pending, row.Name)
			seen[row.Name] = true
		}
	}
	if a.stopThumbnails != nil {
		a.stopThumbnails()
	}
	ctx, cancel := context.WithCancel(ctx)
	a.stopThumbnails = cancel
	a.workers.Go(func() {
		if ctx.Err() != nil {
			return
		}
		index := a.thumbnailSource.localCatalog()
		a.thumbnailSource.load(ctx, index, pending, func(name string, img image.Image) {
			if img == nil {
				return
			}
			bitmap := ui.NewBitmap(img)
			mygo.RunOnMain(func() {
				if a.closed || ctx.Err() != nil {
					return
				}
				a.thumbnails[name] = bitmap
				if a.page == "Browse" {
					a.window.Invalidate()
				}
			})
		})
	})
}

func (a *desktopApp) publish(ctx context.Context) {
	if a.publishing || a.scanning {
		return
	}
	key := a.owner
	owner := a.book.Players[key]
	if owner.UID == "" {
		a.setStatus(a.lang.text("Set the Planet tender’s UID before publishing."))
		return
	}
	d := a.currentDraft()
	names, err := draftNames(d)
	if err != nil {
		a.setStatus(a.lang.errorText(err))
		return
	}
	if len(names) > 50 {
		a.setStatus(a.lang.text("The site accepts at most 50 items per submission."))
		return
	}
	if utf8.RuneCountInString(owner.Nickname) > 15 {
		a.setStatus(a.lang.text("The site accepts nicknames up to 15 characters."))
		return
	}
	if !validShopStarCode(owner.StarCode) {
		message := "The site requires an eight-character Star Code containing at least one letter."
		if owner.StarCode == "" {
			message = "Set this Planet tender’s Star Code before publishing."
		}
		a.setStatus(a.lang.text(message))
		return
	}
	for _, name := range names {
		if utf8.RuneCountInString(name) > 15 {
			a.setStatus(a.lang.format("The site accepts item names up to 15 characters: %s", name))
			return
		}
	}
	detail := a.lang.format("Planet tender UID: %s\nNickname: %s\nStar Code: %s\n\n%s", owner.UID, owner.Nickname, owner.StarCode, strings.Join(names, "、"))
	if !d.CapturedAt.IsZero() && d.CapturedAt.Before(shopDay(time.Now())) {
		detail = a.lang.text("This draft contains items from before today’s shop reset. Verify availability.\n\n") + detail
	}
	a.publishing = true
	a.window.Invalidate()
	choice, err := mygo.Dialog.Message(mygo.MessageOptions{Parent: a.window, Type: mygo.MessageQuestion, Title: a.lang.text("Publish to Starlight Station?"), Message: a.lang.format("Publish %d items to %s?", len(names), shopURL), Detail: detail, Buttons: []string{a.lang.text("Cancel"), a.lang.text("Publish")}, DefaultButton: 0})
	if a.closed {
		return
	}
	if err != nil || choice.Button != 1 {
		a.publishing = false
		if err != nil {
			a.setStatus(a.lang.errorText(err))
		} else {
			a.window.Invalidate()
		}
		return
	}
	if a.book.ClientToken == "" {
		var token [24]byte
		rand.Read(token[:])
		a.book.ClientToken = hex.EncodeToString(token[:])
	}
	if !a.saved() {
		a.publishing = false
		a.window.Invalidate()
		return
	}
	token := a.book.ClientToken
	a.setStatus(a.lang.text("Publishing…"))
	d.unconfirmed = false
	a.workers.Go(func() {
		err := a.site.publish(ctx, owner, token, names)
		mygo.RunOnMain(func() {
			if a.closed {
				return
			}
			a.publishing = false
			if err != nil {
				var rejection *shopRejection
				if errors.As(err, &rejection) {
					if len(rejection.UnknownItems) > 0 {
						a.firstRejectedRow = markRejectedItems(d, rejection.UnknownItems)
						if a.firstRejectedRow != nil {
							a.setStatus("")
							a.saved()
							return
						}
					}
					a.setStatus(a.lang.format("The site rejected publication: %s", a.lang.errorText(rejection)))
				} else if errors.Is(err, errUnconfirmed) {
					d.unconfirmed = true
					a.setStatus("")
				} else {
					a.setStatus(a.lang.errorText(err))
				}
				return
			}
			a.clearDraft(key)
			a.setStatus(a.lang.format("Published %d items for %s.", len(names), owner.label(a.lang)))
			a.saved()
			a.fetchedAt = time.Time{}
		})
	})
}

func validShopStarCode(code string) bool {
	if len(code) != 8 {
		return false
	}
	letter := false
	for _, r := range code {
		if r >= 'A' && r <= 'Z' {
			letter = true
			continue
		}
		if r < '0' || r > '9' {
			return false
		}
	}
	return letter
}

func markRejectedItems(d *draft, names []string) *draftRow {
	var first *draftRow
	rejected := make(map[string]struct{}, len(names))
	for _, name := range names {
		rejected[textKey(strings.TrimSpace(name))] = struct{}{}
	}
	for _, row := range d.Rows {
		row.Rejection = ""
		if _, ok := rejected[textKey(strings.TrimSpace(row.Name))]; ok {
			row.Rejection = "Item name not found in the site’s catalog."
			if first == nil {
				first = row
			}
		}
	}
	return first
}

func (a *desktopApp) clearDraft(key string) {
	if d := a.book.Drafts[key]; d != nil {
		for _, row := range d.Rows {
			if a.firstRejectedRow == row {
				a.firstRejectedRow = nil
			}
			delete(a.crops, row)
		}
	}
	delete(a.book.Drafts, key)
	if key == a.owner {
		a.recentItems = a.recentItems[:0]
		a.captureStatus = a.lang.text("Ready to capture")
		if a.overlay != nil {
			a.overlay.Invalidate()
		}
	}
}
