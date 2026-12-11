package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/locales/zh-Hans"
	"github.com/egoist/mygo/ui"
	"golang.org/x/sys/windows"
)

type desktopApp struct {
	chosenLanguage                    uiLanguage
	lang                              uiLanguage
	window, overlay                   *mygo.Window
	assets, bookPath                  string
	debugCapture                      string
	debugResult                       string
	book                              playerBook
	excluded                          []string
	site                              shopClient
	workers                           sync.WaitGroup
	stop                              func()
	showWelcome, hideWelcome          bool
	closed                            bool
	page                              string
	status, captureStatus             string
	shortcutInput, registeredShortcut string
	shortcutError                     error
	recentItems                       []string
	captureBatch                      uint64
	owner                             string
	takingFrame                       bool
	playerEdit                        player
	editKey                           string
	crops                             map[*draftRow]*ui.Bitmap
	scanning, publishing              bool
	query, lastQuery, cursor          string
	listings                          []shopListing
	listDay, fetchedAt                time.Time
	searching                         bool
	searchStatus                      string
	thumbnailSource                   thumbnailSource
	thumbnails                        map[string]*ui.Bitmap
	stopThumbnails                    context.CancelFunc
	firstRejectedRow                  *draftRow
	focusStarCode                     bool
}

func desktop(assets, dir, debugCapture string, excluded []string) error {
	if debugCapture != "" {
		path, err := filepath.Abs(debugCapture)
		if err != nil {
			return fmt.Errorf("resolve capture export path: %w", err)
		}
		debugCapture = path
	}
	if dir == "" {
		var err error
		dir, err = os.UserConfigDir()
		if err != nil {
			return err
		}
		dir = filepath.Join(dir, "Petit Upload")
	}
	path := filepath.Join(dir, "players.json")
	book, err := loadBook(path)
	if err != nil {
		return err
	}
	a := &desktopApp{assets: assets, bookPath: path, book: book, excluded: excluded, site: newShopClient(), page: "Browse", crops: make(map[*draftRow]*ui.Bitmap)}
	a.thumbnailSource = thumbnailSource{
		dir:    filepath.Join(dir, "item-thumbnails"),
		client: &http.Client{Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}
	a.debugCapture = debugCapture
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.lang = systemLanguage()
	other := english
	if a.lang == english {
		other = simplifiedChinese
	}
	mygo.App.SetLanguages(string(a.lang), string(other))
	mygo.App.WhenReady(func() {
		a.chosenLanguage = uiLanguage(mygo.App.ChosenLocale())
		a.lang = resolveLanguage(a.chosenLanguage, a.lang)
		a.start(ctx, cancel)
	})
	err = mygo.App.Run()
	cancel()
	a.workers.Wait()
	return err
}

func systemLanguage() uiLanguage {
	preferred, _ := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	return defaultLanguage(preferred)
}

func resolveLanguage(chosen, system uiLanguage) uiLanguage {
	if chosen == english || chosen == simplifiedChinese {
		return chosen
	}
	return system
}

func (a *desktopApp) chooseLanguage(chosen uiLanguage) {
	a.chosenLanguage = chosen
	mygo.App.SetLocale(string(chosen))
	lang := resolveLanguage(chosen, systemLanguage())
	if lang == a.lang {
		return
	}
	a.lang = lang
	a.window.SetTitle(a.windowTitle())
	a.searchStatus = ""
	if a.searching {
		a.searchStatus = lang.text("Loading listings…")
	}
	a.captureStatus = ""
	if a.scanning {
		a.captureStatus = lang.text("Reading screenshot…")
	} else if len(a.recentItems) > 0 && a.currentDraft() != nil {
		a.captureStatus = lang.format("%d added · %d in draft", len(a.recentItems), len(a.currentDraft().Rows))
	}
	status := ""
	if a.publishing {
		status = lang.text("Publishing…")
	}
	a.setStatus(status)
}

func (a *desktopApp) showPage(page string) {
	a.page = page
	a.setStatus("")
	a.updateOverlay()
}

func (a *desktopApp) windowTitle() string {
	title := a.lang.text("Petit Upload · Glenn’s Goods")
	if a.debugCapture != "" {
		title += a.lang.text(" · Capture diagnostic")
	}
	return title
}

func (a *desktopApp) start(ctx context.Context, cancel func()) {
	a.showWelcome = !a.book.HideWelcome
	a.stop = cancel
	a.window = mygo.NewWindow(mygo.WindowOptions{Title: a.windowTitle(), Width: 1000, Height: 720, MinWidth: 760, MinHeight: 540, Content: ui.View(func(c *ui.Context) { a.view(ctx, c) })})
	a.shortcutInput = a.book.CaptureShortcut
	if err := mygo.GlobalShortcut.Register(a.book.CaptureShortcut, a.capture); err != nil {
		a.shortcutError = err
	} else {
		a.registeredShortcut = a.book.CaptureShortcut
	}
	a.window.Invalidate()
	a.window.OnClosed(func() {
		a.closed = true
		a.stop()
		if a.registeredShortcut != "" {
			mygo.GlobalShortcut.Unregister(a.registeredShortcut)
		}
		if a.overlay != nil {
			a.overlay.Close()
		}
		mygo.App.Quit()
	})
	a.search(ctx, false)
	a.workers.Go(func() {
		for {
			if a.thumbnailSource.refreshCatalog(ctx) {
				mygo.RunOnMain(func() {
					if !a.closed {
						a.clearThumbnails()
						a.loadThumbnails(ctx)
					}
				})
			}
			timer := time.NewTimer(catalogRefreshInterval)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
		}
	})
	a.workers.Go(func() {
		tick := time.NewTicker(350 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-tick.C:
				mygo.RunOnMain(func() {
					if a.closed {
						return
					}
					a.updateOverlay()
					if !a.listDay.IsZero() && !a.listDay.Equal(shopDay(now)) {
						a.listings, a.cursor, a.listDay = nil, "", time.Time{}
						a.clearThumbnails()
						a.searchStatus = a.lang.text("The shop day reset. Search to load today’s listings.")
						a.window.Invalidate()
					}
				})
			}
		}
	})
}

func (a *desktopApp) saveShortcut() {
	shortcut := strings.TrimSpace(a.shortcutInput)
	if modifier, _, ok := strings.Cut(shortcut, "+"); !ok || strings.TrimSpace(modifier) == "" {
		a.setStatus(a.lang.text("Enter a shortcut with a modifier, such as Ctrl+Shift+F10."))
		return
	}
	// Keep the current shortcut until both registration and saving succeed.
	// MyGo also recognizes equivalent spellings and modifier orderings.
	if mygo.GlobalShortcut.IsRegistered(shortcut) {
		a.shortcutInput = a.registeredShortcut
		a.setStatus(a.lang.format("Capture shortcut is already set to %s.", a.registeredShortcut))
		return
	}
	if err := mygo.GlobalShortcut.Register(shortcut, a.capture); err != nil {
		a.setStatus(a.lang.format("Could not use %s: %v", shortcut, err))
		return
	}
	previous := a.book.CaptureShortcut
	a.book.CaptureShortcut = shortcut
	if !a.saved() {
		a.book.CaptureShortcut = previous
		mygo.GlobalShortcut.Unregister(shortcut)
		return
	}
	if a.registeredShortcut != "" {
		mygo.GlobalShortcut.Unregister(a.registeredShortcut)
	}
	a.shortcutInput, a.registeredShortcut, a.shortcutError = shortcut, shortcut, nil
	a.setStatus(a.lang.format("Capture shortcut set to %s.", shortcut))
}

func (a *desktopApp) saved() bool {
	if err := a.book.save(a.bookPath); err != nil {
		a.status = a.lang.format("Could not save local data: %v", err)
		a.window.Invalidate()
		return false
	}
	return true
}

func (a *desktopApp) setStatus(status string) {
	a.status = status
	a.window.Invalidate()
	if a.overlay != nil {
		a.overlay.Invalidate()
	}
}

func (a *desktopApp) currentDraft() *draft { return a.book.Drafts[a.owner] }

func (a *desktopApp) ownerDraft(owner string) *draft {
	d := a.book.Drafts[owner]
	if d == nil {
		d = &draft{}
		a.book.Drafts[owner] = d
	}
	return d
}

func (a *desktopApp) readyToScan() bool {
	if a.scanning || a.publishing {
		return false
	}
	if a.owner == "" {
		a.captureStatus = a.lang.text("Select the shop’s Planet tender in Petit Upload.")
		a.setStatus(a.captureStatus)
		return false
	}
	return true
}

func (a *desktopApp) capture() {
	if !a.readyToScan() {
		return
	}
	if a.overlay != nil {
		a.overlay.Hide()
	}
	a.takingFrame = true
	lang := a.lang
	a.scan(func(yield func(image.Image, error)) {
		img, err := captureGame()
		mygo.RunOnMain(func() { a.takingFrame = false })
		if a.debugCapture != "" {
			var result string
			if err != nil {
				result = lang.text("No frame exported: capture failed before OCR.")
			} else if saveErr := saveCapture(a.debugCapture, img); saveErr != nil {
				result = lang.format("Could not save %s: %v", a.debugCapture, saveErr)
			} else {
				result = lang.format("Saved %dx%d frame to %s", img.Bounds().Dx(), img.Bounds().Dy(), a.debugCapture)
			}
			mygo.RunOnMain(func() { a.debugResult = result })
		}
		yield(img, err)
	})
}

func saveCapture(path string, img image.Image) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".capture-*.png")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err := errors.Join(png.Encode(f, img), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func (a *desktopApp) importImages() {
	if !a.readyToScan() {
		return
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.window, Title: a.lang.text("Import game screenshots"), Multiple: true, Filters: []mygo.FileFilter{{Name: a.lang.text("Screenshots"), Extensions: []string{"png", "jpg", "jpeg"}}}})
	if err != nil {
		a.setStatus(a.lang.errorText(err))
		return
	}
	if len(paths) == 0 {
		return
	}
	a.scan(func(yield func(image.Image, error)) {
		for _, path := range paths {
			img, err := loadScreenshot(path)
			if err != nil {
				err = fmt.Errorf("%s: %w", filepath.Base(path), err)
			}
			yield(img, err)
		}
	})
}

func (a *desktopApp) pasteImage() {
	if !a.readyToScan() {
		return
	}
	data := mygo.Clipboard.ReadImage()
	if len(data) == 0 {
		a.setStatus(a.lang.text("The clipboard does not contain an image."))
		return
	}
	a.scan(func(yield func(image.Image, error)) {
		img, _, err := image.Decode(bytes.NewReader(data))
		yield(img, err)
	})
}

type scannedRow struct {
	row  *draftRow
	crop *ui.Bitmap
}

func (a *desktopApp) scan(images func(func(image.Image, error))) {
	owner := a.owner
	a.debugResult = ""
	a.recentItems = a.recentItems[:0]
	a.captureBatch++
	a.scanning = true
	a.captureStatus = a.lang.text("Reading screenshot…")
	a.setStatus(a.captureStatus)
	a.workers.Go(func() {
		var rows []scannedRow
		var r *recognizer
		var err, setupErr error
		var index catalog
		images(func(img image.Image, inputErr error) {
			if inputErr != nil {
				err = errors.Join(err, inputErr)
				return
			}
			if r == nil && setupErr == nil {
				r, setupErr = openRecognizer(a.assets)
			}
			if setupErr != nil {
				return
			}
			items, scanErr := recognizeShop(img, r.read, a.excluded)
			if scanErr != nil {
				err = errors.Join(err, scanErr)
				return
			}
			if index == nil {
				index = a.thumbnailSource.localCatalog()
			}
			for _, entry := range items {
				name, suggestions := index.checkOCR(entry.Name)
				if ignoredText(name, a.excluded) {
					continue
				}
				var bitmap *ui.Bitmap
				if cropped, ok := img.(interface {
					SubImage(image.Rectangle) image.Image
				}); ok {
					bitmap = ui.NewBitmap(cropped.SubImage(entry.Region))
				}
				row := &draftRow{Name: name, Confidence: entry.Confidence, Scanned: true}
				if len(suggestions) == 1 {
					row.Suggestion = suggestions[0]
				} else {
					row.Alternatives = suggestions
				}
				rows = append(rows, scannedRow{row: row, crop: bitmap})
			}
		})
		if r != nil {
			err = errors.Join(err, r.close())
		}
		if setupErr != nil {
			err = errors.Join(err, problem("load OCR assets: %w", setupErr))
		}
		mygo.RunOnMain(func() {
			if a.closed {
				return
			}
			a.scanning = false
			a.takingFrame = false
			a.finishScan(owner, rows, err)
		})
	})
}

func (a *desktopApp) finishScan(owner string, scanned []scannedRow, err error) {
	added := 0
	if len(scanned) > 0 {
		d := a.ownerDraft(owner)
		for _, scan := range scanned {
			key := textKey(scan.row.Name)
			if key != "" && slices.ContainsFunc(d.Rows, func(row *draftRow) bool { return textKey(row.Name) == key }) {
				continue
			}
			d.Rows = append(d.Rows, scan.row)
			a.crops[scan.row] = scan.crop
			a.recentItems = append(a.recentItems, strings.TrimSpace(scan.row.Name))
			added++
		}
		if added > 0 && d.CapturedAt.IsZero() {
			d.CapturedAt = time.Now()
		}
	}
	switch {
	case added > 0:
		a.captureStatus = a.lang.format("%d added · %d in draft", added, len(a.currentDraft().Rows))
	case err != nil:
		a.captureStatus = a.lang.text("Screenshot not read")
	case len(scanned) > 0:
		a.captureStatus = a.lang.text("Already in draft")
	default:
		a.captureStatus = a.lang.text("No items found")
	}
	status := a.captureStatus
	if err != nil {
		status += ": " + a.lang.errorText(err)
	}
	if a.debugResult != "" {
		status = a.debugResult + " | " + status
	}
	a.setStatus(status)
	if added > 0 {
		a.saved()
	}
}

func (a *desktopApp) wantsOverlay() bool {
	return a.page == "Contribute" && a.book.Overlay && !a.takingFrame
}

func (a *desktopApp) updateOverlay() {
	if !a.wantsOverlay() {
		if a.overlay != nil && a.overlay.IsVisible() {
			a.overlay.Hide()
		}
		return
	}
	x, y, w, h, ok := gameWorkArea()
	if !ok {
		if a.overlay != nil && a.overlay.IsVisible() {
			a.overlay.Hide()
		}
		return
	}
	width := min(392, max(1, w-32))
	height := min(max(1, h-82), overlayHeight(width, len(a.recentItems)))
	px, py := x+16, max(y, y+h-height-66)
	if a.book.OverlaySide == 1 {
		px = max(x, x+w-width-16)
	}
	if a.overlay == nil {
		// A non-focusable flyout receives clicks without activating its
		// window, so the foreground-game check still holds during capture.
		a.overlay = mygo.NewFlyout(mygo.FlyoutOptions{Parent: a.window, Width: width, Height: height, Hidden: true, Content: ui.View(a.overlayView)})
		a.overlay.SetAlwaysOnTop(true)
		a.overlay.Invalidate()
	}
	bounds := mygo.Rectangle{X: px, Y: py, Width: width, Height: height}
	if a.overlay.Bounds() != bounds {
		a.overlay.SetBounds(bounds)
	}
	if !a.overlay.IsVisible() {
		a.overlay.ShowInactive()
	}
}

func (a *desktopApp) copyText(s, status string) {
	mygo.Clipboard.WriteText(s)
	a.setStatus(a.lang.text(status))
}

func (a *desktopApp) openSite() {
	if err := mygo.Shell.OpenExternal(shopURL); err != nil {
		a.setStatus(a.lang.errorText(err))
	}
}

func draftNames(d *draft) ([]string, error) {
	if d == nil || len(d.Rows) == 0 {
		return nil, problem("add at least one item")
	}
	var names []string
	seen := make(map[string]bool)
	for i, row := range d.Rows {
		name := strings.TrimSpace(row.Name)
		if name == "" || strings.ContainsAny(name, "\r\n") {
			return nil, problem("enter one item name on row %d", i+1)
		}
		key := textKey(name)
		if !seen[key] {
			names = append(names, name)
			seen[key] = true
		}
	}
	return names, nil
}
