package catalog

import (
	"crypto/sha1"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
)

// Images downloads pictures (icons, screenshots) on goroutines of their
// own, a few at a time, keeping them on disk and in memory. Get is quick,
// for every frame: nil until the picture arrives, then Changed is called.
type Images struct {
	Dir     string // the disk cache; "" is ~/.cache/stratotanker-v2/images
	Changed func()

	once  sync.Once
	slots chan struct{}
	mu    sync.Mutex
	got   map[string]ui.ImageSource
	asked map[string]bool
}

func (im *Images) init() {
	im.once.Do(func() {
		im.slots = make(chan struct{}, 6)
		im.got = map[string]ui.ImageSource{}
		im.asked = map[string]bool{}
		if im.Dir == "" {
			dir, _ := os.UserCacheDir()
			im.Dir = filepath.Join(dir, "stratotanker-v2", "images")
		}
	})
}

// Get is the picture of an address (http(s), or a file path), nil while it
// downloads or if it cannot.
func (im *Images) Get(src string) ui.ImageSource {
	if src == "" {
		return nil
	}
	im.init()
	im.mu.Lock()
	defer im.mu.Unlock()
	if img, ok := im.got[src]; ok {
		return img
	}
	if !im.asked[src] {
		im.asked[src] = true
		go im.load(src)
	}
	return nil
}

func (im *Images) load(src string) {
	im.slots <- struct{}{}
	defer func() { <-im.slots }()
	data, err := im.read(src)
	var img ui.ImageSource
	if err == nil {
		img, _ = ui.DecodeImage(data)
	}
	im.mu.Lock()
	if img != nil {
		im.got[src] = img
	}
	im.mu.Unlock()
	if img != nil && im.Changed != nil {
		im.Changed()
	}
}

func (im *Images) read(src string) ([]byte, error) {
	if !strings.HasPrefix(src, "http://") && !strings.HasPrefix(src, "https://") {
		return os.ReadFile(strings.TrimPrefix(src, "file://"))
	}
	sum := sha1.Sum([]byte(src))
	path := filepath.Join(im.Dir, hex.EncodeToString(sum[:]))
	if info, err := os.Stat(path); err == nil && time.Since(info.ModTime()) < 7*24*time.Hour {
		return os.ReadFile(path)
	}
	client := &http.Client{Timeout: 30 * time.Second}
	res, err := client.Get(src)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, os.ErrNotExist
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if os.MkdirAll(im.Dir, 0o755) == nil {
		tmp := path + ".part"
		if os.WriteFile(tmp, data, 0o644) == nil {
			os.Rename(tmp, path)
		}
	}
	return data, nil
}
