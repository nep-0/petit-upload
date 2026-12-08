package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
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
	a.listingMatches = nil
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
		if !seen[row.Name] {
			pending = append(pending, row.Name)
			seen[row.Name] = true
		}
	}
	loaded := make(map[string]bool, len(a.thumbnails))
	for name, bitmap := range a.thumbnails {
		loaded[name] = bitmap != nil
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
		matches := make(map[string]catalogMatch, len(pending))
		var names []string
		for _, raw := range pending {
			if ctx.Err() != nil {
				return
			}
			match := index.resolve(raw)
			matches[raw] = match
			for _, name := range match.names {
				if name != "" && !loaded[name] {
					names = append(names, name)
					loaded[name] = true
				}
			}
		}
		mygo.RunOnMain(func() {
			if !a.closed && ctx.Err() == nil {
				a.listingMatches = matches
				a.window.Invalidate()
			}
		})
		a.thumbnailSource.load(ctx, index, names, func(name string, img image.Image) {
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
	if owner.StarCode != "" && (len(owner.StarCode) != 8 || strings.IndexFunc(owner.StarCode, func(r rune) bool { return !(r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') }) >= 0) {
		a.setStatus(a.lang.text("The site expects an eight-character Star Code."))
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
	a.workers.Go(func() {
		err := a.site.publish(ctx, owner, token, names)
		mygo.RunOnMain(func() {
			if a.closed {
				return
			}
			a.publishing = false
			if err != nil {
				a.setStatus(a.lang.errorText(err))
				return
			}
			a.clearDraft(key)
			a.setStatus(a.lang.format("Published %d items for %s.", len(names), owner.label(a.lang)))
			a.saved()
			a.fetchedAt = time.Time{}
		})
	})
}

func (a *desktopApp) clearDraft(key string) {
	if d := a.book.Drafts[key]; d != nil {
		for _, row := range d.Rows {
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
