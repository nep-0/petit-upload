package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json/v2"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	wikiIconBase           = "https://patchwiki.biligame.com/images/xbgd/"
	thumbnailIndexURL      = "https://raw.githubusercontent.com/architect9331/MaaPetit/HEAD/client/src/data/aggregatorWikiIcons.json"
	catalogRefreshInterval = 24 * time.Hour
	maxThumbnailBytes      = 512 << 10
)

var wikiIconPath = regexp.MustCompile(`^[0-9a-f]/[0-9a-f]{2}/[A-Za-z0-9_-]+\.(png|webp|jpe?g)$`)

//go:embed catalog-data/aggregatorWikiIcons.json
var bundledCatalogJSON []byte

var bundledCatalog = sync.OnceValue(func() catalog { return decodeCatalog(bundledCatalogJSON) })

type thumbnailSource struct {
	dir         string
	client      *http.Client
	initIndex   sync.Once
	index       atomic.Pointer[catalog]
	lastRefresh time.Time // Set during initialization, then owned by the refresh worker.
}

// load reports each requested name once, including misses, unless canceled.
func (s *thumbnailSource) load(ctx context.Context, index catalog, names []string, show func(string, image.Image)) {
	var missing []string
	for _, name := range names {
		if ctx.Err() != nil {
			return
		}
		if img := s.cached(index[name]); img != nil {
			show(name, img)
		} else {
			missing = append(missing, name)
		}
	}
	if len(missing) == 0 || ctx.Err() != nil {
		return
	}
	var workers sync.WaitGroup
	const concurrency = 4
	for i := range min(len(missing), concurrency) {
		workers.Go(func() {
			for j := i; j < len(missing) && ctx.Err() == nil; j += concurrency {
				name := missing[j]
				var img image.Image
				if path := index[name]; path != "" {
					img = s.download(ctx, path)
				}
				show(name, img)
			}
		})
	}
	workers.Wait()
}

// refreshCatalog runs on the app's single background catalog worker. Readers
// keep using the previous snapshot until a complete replacement is available.
func (s *thumbnailSource) refreshCatalog(ctx context.Context) bool {
	current := s.localCatalog()
	if time.Since(s.lastRefresh) < catalogRefreshInterval {
		return false
	}
	data := s.get(ctx, thumbnailIndexURL, catalogByteLimit)
	index := decodeCatalog(data)
	if len(index) == 0 || ctx.Err() != nil {
		return false
	}
	s.cache(s.indexPath(), data)
	s.lastRefresh = time.Now()
	if maps.Equal(current, index) {
		return false
	}
	s.index.Store(&index)
	return true
}

const catalogByteLimit = 4 << 20

func (s *thumbnailSource) indexPath() string {
	return filepath.Join(s.dir, "catalog.json")
}

// localCatalog never waits for the network, so capture stays offline.
func (s *thumbnailSource) localCatalog() catalog {
	s.initIndex.Do(func() {
		index := bundledCatalog()
		if f, err := os.Open(s.indexPath()); err == nil {
			defer f.Close()
			if cached := decodeCatalog(readThumbnailData(f, catalogByteLimit)); len(cached) != 0 {
				index = cached
				if info, err := f.Stat(); err == nil {
					s.lastRefresh = info.ModTime()
				}
			}
		}
		s.index.Store(&index)
	})
	return *s.index.Load()
}

func decodeCatalog(data []byte) catalog {
	var paths catalog
	if json.Unmarshal(data, &paths) != nil {
		return nil
	}
	for name, path := range paths {
		if name == "" || !wikiIconPath.MatchString(path) {
			return nil
		}
	}
	return paths
}

func (s *thumbnailSource) get(ctx context.Context, link string, limit int64) []byte {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("User-Agent", "PetitUpload (https://github.com/nep-0/petit-upload)")
	resp, err := s.client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	return readThumbnailData(resp.Body, limit)
}

func readThumbnailData(r io.Reader, limit int64) []byte {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil
	}
	return data
}

func (s *thumbnailSource) cachePath(path string) string {
	return filepath.Join(s.dir, fmt.Sprintf("icon-%x", sha256.Sum256([]byte(path))))
}

func (s *thumbnailSource) cached(path string) image.Image {
	if path == "" {
		return nil
	}
	f, err := os.Open(s.cachePath(path))
	if err != nil {
		return nil
	}
	defer f.Close()
	return decodeThumbnail(readThumbnailData(f, maxThumbnailBytes))
}

func (s *thumbnailSource) download(ctx context.Context, path string) image.Image {
	data := s.get(ctx, wikiIconBase+path, maxThumbnailBytes)
	img := decodeThumbnail(data)
	if img != nil {
		s.cache(s.cachePath(path), data)
	}
	return img
}

func (s *thumbnailSource) cache(path string, data []byte) {
	if os.MkdirAll(s.dir, 0700) != nil {
		return
	}
	f, err := os.CreateTemp(s.dir, "thumbnail-*")
	if err != nil {
		return
	}
	defer os.Remove(f.Name())
	_, writeErr := f.Write(data)
	if closeErr := f.Close(); writeErr == nil && closeErr == nil {
		// Caching is best effort; the Browse row can still display the image.
		_ = os.Rename(f.Name(), path)
	}
}

func decodeThumbnail(data []byte) image.Image {
	r := bytes.NewReader(data)
	cfg, _, err := image.DecodeConfig(r)
	if err != nil || cfg.Width > 1024 || cfg.Height > 1024 {
		return nil
	}
	r.Reset(data)
	img, _, err := image.Decode(r)
	if err != nil {
		return nil
	}
	if cfg.Width > 96 || cfg.Height > 96 {
		scale := max(cfg.Width, cfg.Height)
		small := image.NewRGBA(image.Rect(0, 0, max(1, cfg.Width*96/scale), max(1, cfg.Height*96/scale)))
		draw.ApproxBiLinear.Scale(small, small.Bounds(), img, img.Bounds(), draw.Src, nil)
		return small
	}
	return img
}
