package main

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type player struct {
	UID      string `json:"uid"`
	StarCode string `json:"starCode"`
	Nickname string `json:"nickname"`
	Mine     bool   `json:"mine"`
}

func (p player) label(lang uiLanguage) string {
	label := p.Nickname
	if label == "" {
		label = p.UID
		if label == "" {
			label = p.StarCode
		}
	}
	if p.Mine {
		return lang.format("My planet · %s", label)
	}
	return label
}

func (p player) key() string {
	if p.UID != "" {
		return "uid:" + p.UID
	}
	return "star:" + p.StarCode
}

func normalizePlayer(p player) (player, error) {
	p.UID = strings.TrimSpace(p.UID)
	p.StarCode = strings.ToUpper(strings.TrimSpace(p.StarCode))
	p.Nickname = strings.TrimSpace(p.Nickname)
	if p.UID == "" && p.StarCode == "" {
		return p, problem("enter a UID or Star Code")
	}
	if p.UID != "" && (len(p.UID) != 9 || strings.IndexFunc(p.UID, func(r rune) bool { return r < '0' || r > '9' }) >= 0) {
		return p, problem("UID must be nine digits")
	}
	return p, nil
}

type draftRow struct {
	Name         string   `json:"name"`
	Suggestion   string   `json:"suggestion,omitempty"`
	Alternatives []string `json:"alternatives,omitempty"`
	Confidence   float32  `json:"confidence"`
	Scanned      bool     `json:"scanned"`
	Rejection    string   `json:"rejection,omitempty"`
}

type draft struct {
	Rows        []*draftRow `json:"rows"`
	CapturedAt  time.Time   `json:"capturedAt"`
	unconfirmed bool
}

const defaultCaptureShortcut = "Ctrl+Shift+F10"

type playerBook struct {
	Players         map[string]player `json:"players"`
	Drafts          map[string]*draft `json:"drafts"`
	Overlay         bool              `json:"overlay"`
	OverlaySide     int               `json:"overlaySide"`
	CaptureShortcut string            `json:"captureShortcut"`
	ClientToken     string            `json:"clientToken"`
	HideWelcome     bool              `json:"hideWelcome,omitempty"`
}

func loadBook(path string) (playerBook, error) {
	book := playerBook{CaptureShortcut: defaultCaptureShortcut}
	data, err := os.ReadFile(path)
	if err == nil {
		if err := json.Unmarshal(data, &book); err != nil {
			return book, fmt.Errorf("read saved Planet tenders: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return book, err
	}
	if book.Players == nil {
		book.Players = make(map[string]player)
	}
	if book.Drafts == nil {
		book.Drafts = make(map[string]*draft)
	}
	return book, nil
}

func (b *playerBook) save(path string) error {
	data, err := json.Marshal(b)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".players-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, writeErr := f.Write(data)
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
