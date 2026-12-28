package imgload

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	f, err := os.Create(filepath.Join(dir, "my picture.png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, image.NewGray(image.Rect(0, 0, 2, 3))); err != nil {
		t.Fatal(err)
	}
	f.Close()
	for _, ref := range []string{"my picture.png", "my%20picture.png"} {
		if cfg, ok := Load(ref, dir); !ok || cfg.Width != 2 || cfg.Height != 3 {
			t.Errorf("%s: %v %+v", ref, ok, cfg)
		}
	}
	// Used to read until the memory was full.
	for _, ref := range []string{"/dev/zero", ".", "nix%zz.png"} {
		if _, ok := Load(ref, dir); ok {
			t.Errorf("%s was accepted", ref)
		}
	}
}
