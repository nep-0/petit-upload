package main

import (
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"

	"github.com/amikos-tech/pure-onnx/ort"
	"golang.org/x/image/draw"
)

const (
	inputWidth  = 320
	inputHeight = 48
	steps       = 40
	classes     = 18385
)

type recognizer struct {
	session *ort.AdvancedSession
	input   *ort.Tensor[float32]
	output  *ort.Tensor[float32]
	labels  []string
}

func openRecognizer(dir string) (_ *recognizer, err error) {
	dir, err = filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	dict, err := os.ReadFile(filepath.Join(dir, "dict.txt"))
	if err != nil {
		return nil, err
	}
	labels := strings.Split(strings.TrimRight(strings.ReplaceAll(string(dict), "\r\n", "\n"), "\n"), "\n")
	if len(labels)+2 != classes {
		return nil, fmt.Errorf("expected %d dictionary entries, got %d", classes-2, len(labels))
	}
	labels = append(labels, " ") // Output class zero is the CTC blank, not a dictionary entry.

	if err := ort.SetSharedLibraryPath(filepath.Join(dir, "onnxruntime.dll")); err != nil {
		return nil, err
	}
	if err := ort.InitializeEnvironment(); err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, ort.DestroyEnvironment())
		}
	}()
	in, err := ort.NewEmptyTensor[float32](ort.Shape{1, 3, inputHeight, inputWidth})
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, in.Destroy())
		}
	}()
	out, err := ort.NewEmptyTensor[float32](ort.Shape{1, steps, classes})
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, out.Destroy())
		}
	}()
	session, err := ort.NewAdvancedSession(filepath.Join(dir, "recognition.onnx"),
		[]string{"x"}, []string{"fetch_name_0"}, []ort.Value{in}, []ort.Value{out}, nil)
	if err != nil {
		return nil, err
	}
	return &recognizer{session: session, input: in, output: out, labels: labels}, nil
}

func (r *recognizer) close() error {
	return errors.Join(r.session.Destroy(), r.output.Destroy(), r.input.Destroy(), ort.DestroyEnvironment())
}

func (r *recognizer) read(img image.Image, box image.Rectangle) (item, error) {
	if box.Empty() {
		return item{}, fmt.Errorf("screenshot is too small for the text region")
	}
	w := min(inputWidth, (box.Dx()*inputHeight+box.Dy()-1)/box.Dy())
	resized := image.NewRGBA(image.Rect(0, 0, w, inputHeight))
	draw.ApproxBiLinear.Scale(resized, resized.Bounds(), img, box, draw.Src, nil)
	data := r.input.GetData()
	clear(data)
	const plane = inputWidth * inputHeight
	for y := range inputHeight {
		for x := range w {
			p := resized.PixOffset(x, y)
			i := y*inputWidth + x
			for c := range 3 {
				data[c*plane+i] = float32(resized.Pix[p+2-c])/127.5 - 1
			}
		}
	}
	if err := r.session.Run(); err != nil {
		return item{}, fmt.Errorf("recognize line: %w", err)
	}
	return decodeLine(r.output.GetData(), r.labels), nil
}

func decodeLine(scores []float32, labels []string) item {
	var text strings.Builder
	var total float32
	var count, previous int
	for row := range steps {
		values := scores[row*classes : (row+1)*classes]
		best := 0
		for i, score := range values[1:] {
			if score > values[best] {
				best = i + 1
			}
		}
		if best != 0 && best != previous {
			text.WriteString(labels[best-1])
			total += values[best]
			count++
		}
		previous = best
	}
	if count == 0 {
		return item{}
	}
	return item{Name: strings.TrimSpace(text.String()), Confidence: total / float32(count)}
}
