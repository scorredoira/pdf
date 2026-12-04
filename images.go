package pdf

import (
	"bytes"
	"errors"
	"fmt"
	"image"

	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	_ "golang.org/x/image/webp"
)

// MaxImagePixels is the most an image of a document may measure: 50 megapixels, what a phone
// camera writes (8000×6000). A decoder allocates width×height×4 bytes from the header alone,
// so the header is judged before any pixel is read.
const MaxImagePixels = 50_000_000

// ErrImageTooLarge is the error of an image over MaxImagePixels.
var ErrImageTooLarge = errors.New("image over the pixel budget")

// decodeImageConfig reads an image's size and format from its header, refusing one over
// MaxImagePixels.
func decodeImageConfig(data []byte) (image.Config, string, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return image.Config{}, "", err
	}
	pixels := int64(cfg.Width) * int64(cfg.Height)
	if pixels > MaxImagePixels {
		return image.Config{}, "", fmt.Errorf("%w: %dx%d is over the %d megapixel limit",
			ErrImageTooLarge, cfg.Width, cfg.Height, MaxImagePixels/1_000_000)
	}
	return cfg, format, nil
}
