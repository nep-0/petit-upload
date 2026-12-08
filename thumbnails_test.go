package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type thumbnailTransport func(*http.Request) (*http.Response, error)

func (f thumbnailTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestThumbnailLoad(t *testing.T) {
	var pngData bytes.Buffer
	icon := image.NewNRGBA(image.Rect(0, 0, 96, 96))
	pixel := color.NRGBA{R: 102, G: 44, A: 255}
	icon.SetNRGBA(0, 0, pixel)
	if err := png.Encode(&pngData, icon); err != nil {
		t.Fatal(err)
	}
	const name = "天蓝翻袖T恤"
	var offline atomic.Bool
	s := thumbnailSource{dir: t.TempDir(), client: &http.Client{Transport: thumbnailTransport(func(r *http.Request) (*http.Response, error) {
		if offline.Load() {
			t.Errorf("cached thumbnail caused network request to %s", r.URL.Host)
			return nil, fmt.Errorf("offline")
		}
		var body io.Reader
		switch r.URL.Host {
		case "raw.githubusercontent.com":
			body = strings.NewReader(`{"天蓝翻袖T恤":"1/12/shirt.png","坏图":"1/12/broken.png"}`)
		case "patchwiki.biligame.com":
			switch r.URL.Path {
			case "/images/xbgd/1/12/broken.png":
				body = strings.NewReader("not an image")
			case "/images/xbgd/1/12/shirt.png":
				body = bytes.NewReader(pngData.Bytes())
			default:
				t.Errorf("unexpected image path %s", r.URL.Path)
				return nil, fmt.Errorf("unexpected image path")
			}
		default:
			t.Errorf("unexpected image source %s", r.URL.Host)
			return nil, fmt.Errorf("unexpected host")
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(body)}, nil
	})}}
	var mu sync.Mutex
	got := make(map[string]image.Image)
	show := func(name string, img image.Image) {
		mu.Lock()
		defer mu.Unlock()
		got[name] = img
	}
	key := catalogName("　天蓝翻袖Ｔ恤  ")
	if !s.refreshCatalog(t.Context()) {
		t.Fatal("valid catalog was not adopted")
	}
	s.load(t.Context(), s.localCatalog(), []string{key, "未知物品", "坏图", "外站"}, show)
	if img := got[name]; img == nil || color.NRGBAModel.Convert(img.At(0, 0)) != pixel {
		t.Fatalf("live result for %q = %v, want the matching icon", name, img)
	}
	for _, miss := range []string{"未知物品", "坏图", "外站"} {
		if img, ok := got[miss]; !ok || img != nil {
			t.Errorf("result for %q = %v (reported: %t), want a reported miss", miss, img, ok)
		}
	}
	offline.Store(true)
	clear(got)
	fromDisk := &thumbnailSource{dir: s.dir, client: s.client}
	index := fromDisk.localCatalog()
	if got := index.resolve(name).names; len(got) != 1 || got[0] != name {
		t.Fatalf("offline catalog match = %q, want %q", got, name)
	}
	fromDisk.load(t.Context(), index, []string{key}, show)
	if img := got[name]; img == nil || color.NRGBAModel.Convert(img.At(0, 0)) != pixel {
		t.Errorf("offline result for %q = %v, want the cached icon", name, img)
	}
}

func TestCatalogRefresh(t *testing.T) {
	const item = "新图鉴商品"
	const path = "1/12/new.png"
	var body string
	var requests int
	s := thumbnailSource{dir: t.TempDir(), client: &http.Client{Transport: thumbnailTransport(func(r *http.Request) (*http.Response, error) {
		requests++
		if body == "" {
			return nil, fmt.Errorf("offline")
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}}
	checkFallback := func(s *thumbnailSource) {
		t.Helper()
		if got, _ := s.localCatalog().checkOCR("白色编织挂毯-"); got != "白色编织挂毯" {
			t.Errorf("offline OCR = %q, want bundled catalog correction", got)
		}
	}
	checkFallback(&s)
	if requests != 0 {
		t.Fatalf("local OCR made %d network requests", requests)
	}
	if s.refreshCatalog(t.Context()) {
		t.Fatal("network failure replaced the bundled catalog")
	}
	checkFallback(&s)
	body = `{"新图鉴商品":"1/12/new.png"}`
	if !s.refreshCatalog(t.Context()) || s.localCatalog()[item] != path {
		t.Fatalf("refresh did not adopt %q", item)
	}
	before := requests
	fromDisk := &thumbnailSource{dir: s.dir, client: s.client}
	if fromDisk.localCatalog()[item] != path || fromDisk.refreshCatalog(t.Context()) || requests != before {
		t.Fatal("fresh cached catalog was not reused across launches")
	}
	old := time.Now().Add(-2 * catalogRefreshInterval)
	if err := os.Chtimes(s.indexPath(), old, old); err != nil {
		t.Fatal(err)
	}
	stale := &thumbnailSource{dir: s.dir, client: s.client}
	for _, invalid := range []string{"", "{}", `{"新图鉴商品":"https://example.com/bad.png"}`, `{"unfinished":`} {
		body = invalid
		if stale.refreshCatalog(t.Context()) || stale.localCatalog()[item] != path {
			t.Errorf("refresh with %q discarded the last usable catalog", body)
		}
	}
	if got := (&thumbnailSource{dir: s.dir}).localCatalog()[item]; got != path {
		t.Errorf("persisted entry = %q, want %q", got, path)
	}
	body = `{"新图鉴商品":"a/ab/updated.png"}`
	if !stale.refreshCatalog(t.Context()) || stale.localCatalog()[item] != "a/ab/updated.png" {
		t.Fatal("stale cache was not replaced by an updated catalog")
	}
	if got := (&thumbnailSource{dir: s.dir}).localCatalog()[item]; got != "a/ab/updated.png" {
		t.Errorf("updated catalog was not persisted: %q", got)
	}
	if err := os.WriteFile(s.indexPath(), []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	checkFallback(&thumbnailSource{dir: s.dir})
}
