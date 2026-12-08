// Petit Upload captures and reviews Glenn's Goods listings on Windows.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"os"
	"path/filepath"

	_ "image/jpeg"
	_ "image/png"
)

func main() {
	assets := flag.String("assets", "", "directory containing the OCR model, dictionary, and ONNX Runtime DLL")
	data := flag.String("data", "", "directory for the local player book and drafts")
	debugCapture := flag.String("debug-capture", "", "save the latest live capture as a PNG at this path (desktop only)")
	var excluded []string
	flag.Func("exclude", "ignore an exact OCR text match; repeat for multiple values", func(value string) error {
		if textKey(value) == "" {
			return fmt.Errorf("excluded text must not be empty")
		}
		excluded = append(excluded, value)
		return nil
	})
	flag.Parse()
	if *assets == "" {
		*assets = ".ocr-assets"
		if exe, err := os.Executable(); err == nil {
			bundled := filepath.Join(filepath.Dir(exe), ".ocr-assets")
			if _, err := os.Stat(bundled); err == nil {
				*assets = bundled
			}
		}
	}
	if flag.NArg() == 0 {
		if err := desktop(*assets, *data, *debugCapture, excluded); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if err := run(*assets, flag.Args(), excluded); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(assets string, paths, excluded []string) (err error) {
	r, err := openRecognizer(assets)
	if err != nil {
		return fmt.Errorf("load OCR assets: %w", err)
	}
	defer func() { err = errors.Join(err, r.close()) }()
	enc := json.NewEncoder(os.Stdout)
	for _, path := range paths {
		items, readErr := readScreenshot(path, r.read, excluded)
		if readErr != nil {
			err = errors.Join(err, fmt.Errorf("%s: %w", path, readErr))
			continue
		}
		result := struct {
			Screenshot string `json:"screenshot"`
			Items      []item `json:"items"`
		}{path, items}
		if encodeErr := enc.Encode(result); encodeErr != nil {
			return errors.Join(err, encodeErr)
		}
	}
	return err
}

func readScreenshot(path string, recognize recognizeLine, excluded []string) ([]item, error) {
	img, err := loadScreenshot(path)
	if err != nil {
		return nil, err
	}
	return recognizeShop(img, recognize, excluded)
}

func loadScreenshot(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}
	return img, nil
}
