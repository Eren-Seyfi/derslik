//go:build !windows

package capture

import (
	"bytes"
	"image/jpeg"
	"testing"
)

func TestFit(t *testing.T) {
	for _, c := range [][6]int{
		{1920, 1080, 320, 180, 320, 180}, {1280, 1024, 320, 180, 225, 180}, {3440, 1440, 320, 180, 320, 133},
		{200, 100, 320, 180, 200, 100}, {1080, 1920, 320, 180, 101, 180}, {10000, 1, 320, 180, 320, 1},
	} {
		if w, h := Fit(c[0], c[1], c[2], c[3]); w != c[4] || h != c[5] {
			t.Errorf("Fit(%v) = %d, %d", c, w, h)
		}
	}
}

func TestEncodeFakeScreen(t *testing.T) {
	img, err := NewFake(1920, 1080).Capture()
	if err != nil {
		t.Fatal(err)
	}
	var e Encoder
	data, w, h, err := e.Encode(img, 320, 180)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width != w || cfg.Height != h || w != 320 || h != 180 {
		t.Fatalf("got %+v, %v", cfg, err)
	}
}
