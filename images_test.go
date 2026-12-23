package pdf

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"io"
	"os"
	"testing"
)

func writeImage(data []byte) error {
	encoded := base64.RawStdEncoding.EncodeToString(data)
	return WriteFromXML(`<document><page><image data="`+encoded+
		`" imgWidth="60" imgHeight="40"/></page></document>`, io.Discard)
}

// gopdf draws PNG and JPEG only: a WebP, with transparency or without, and a GIF are drawn too.
func TestAnImageGopdfDoesNotReadIsDrawn(t *testing.T) {
	for _, name := range []string{"blue-purple-pink.lossy.webp", "yellow_rose.lossy-with-alpha.webp"} {
		data, err := os.ReadFile("testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if err := writeImage(data); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}

	var buf bytes.Buffer
	picture := image.NewPaletted(image.Rect(0, 0, 6, 4), color.Palette{color.White, color.Black})
	if err := gif.Encode(&buf, picture, nil); err != nil {
		t.Fatal(err)
	}
	if err := writeImage(buf.Bytes()); err != nil {
		t.Errorf("gif: %v", err)
	}
}

func TestAPNGIsDrawnAsItIs(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 6, 4))); err != nil {
		t.Fatal(err)
	}

	drawable, err := drawableImage(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(buf.Bytes(), drawable) {
		t.Error("the PNG was changed")
	}
}

func TestWhatIsNoImageIsAnError(t *testing.T) {
	err := writeImage([]byte("not an image"))
	if !errors.Is(err, image.ErrFormat) {
		t.Errorf("got %v", err)
	}
}
