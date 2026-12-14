package ui

import (
	"embed"
	"image"
	"sync"
)

// vnBackdropEmbeddedFS holds the backdrops built into the client. They are
// used only when the client data has no backdrop for any key of a map, so a
// loose file, a GRF entry or a streamed file always wins. See
// docs/vn-backdrops.md.
//
//go:embed vn_backdrop/*.jpg
var vnBackdropEmbeddedFS embed.FS

const vnBackdropEmbeddedDir = "vn_backdrop/"

var vnBackdropEmbeddedCache = struct {
	sync.Mutex
	images map[string]image.Image // nil: no embedded art for the key
}{images: map[string]image.Image{}}

// vnBackdropEmbedded returns the built-in backdrop for key, or nil.
func vnBackdropEmbedded(key string) image.Image {
	if key == "" {
		return nil
	}
	vnBackdropEmbeddedCache.Lock()
	defer vnBackdropEmbeddedCache.Unlock()
	if img, ok := vnBackdropEmbeddedCache.images[key]; ok {
		return img
	}
	var img image.Image
	for _, ext := range vnBackdropExts {
		data, err := vnBackdropEmbeddedFS.ReadFile(vnBackdropEmbeddedDir + key + ext)
		if err != nil {
			continue
		}
		if decoded, ok := vnBackdropDecode(data); ok {
			img = decoded
			break
		}
	}
	vnBackdropEmbeddedCache.images[key] = img
	return img
}
