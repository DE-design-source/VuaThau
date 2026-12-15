package storage

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"math/rand/v2"
	"testing"

	"vuathau/backend/internal/pkg/imaging"
)

// sitePhoto: ảnh giả gần giống ảnh chụp công trình (mảng màu, cạnh, nhiễu hạt) cỡ ảnh app 1920x1440.
func sitePhoto(t *testing.T) []byte {
	t.Helper()
	rnd := rand.New(rand.NewPCG(7, 11))
	w, h := 1920, 1440
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			// trời sáng phía trên, tường xám, giàn giáo (sọc), nhiễu hạt như cảm biến điện thoại
			v := 120 + 60*math.Sin(float64(x)/37)*math.Cos(float64(y)/53)
			if y < h/3 {
				v = 200 - float64(y)/20
			}
			if (x/24)%7 == 0 || (y/30)%9 == 0 {
				v -= 70
			}
			n := float64(rnd.IntN(28)) - 14
			c := func(k float64) uint8 { return uint8(max(0, min(255, v*k+n))) }
			img.SetRGBA(x, y, color.RGBA{c(1), c(0.95), c(0.85), 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// Ảnh nhỏ thẻ bản đồ: cạnh dài 480px, nhẹ hơn hẳn ảnh cỡ thẻ; bản che SĐT cỡ nhỏ vẫn che.
func TestThumb(t *testing.T) {
	f, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	src := sitePhoto(t)
	sum := sha256.Sum256(src)
	sha := hex.EncodeToString(sum[:])
	if err := f.SavePhoto(sha, src, nil); err != nil {
		t.Fatal(err)
	}
	card, err := f.ReadCard(sha)
	if err != nil {
		t.Fatal(err)
	}
	thumb, err := f.ReadSized(sha, SizeThumb)
	if err != nil {
		t.Fatal(err)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(thumb))
	if err != nil || max(cfg.Width, cfg.Height) != ThumbSize {
		t.Fatalf("cỡ ảnh nhỏ: %+v %v", cfg, err)
	}
	t.Logf("ảnh gốc %d KB, cỡ thẻ 640px %d KB, ảnh nhỏ 480px q%d %d KB", len(src)/1024, len(card)/1024, ThumbQuality, len(thumb)/1024)
	if len(thumb)*2 > len(card) {
		t.Fatalf("ảnh nhỏ %d B không nhẹ hơn nửa ảnh thẻ %d B", len(thumb), len(card))
	}
	again, _ := f.ReadThumb(sha)
	if !bytes.Equal(again, thumb) {
		t.Fatal("lần sau đọc file đã lưu")
	}
	// che SĐT ở góc trên trái: vùng đó mất chi tiết (điểm ảnh kề nhau gần như không khác nhau)
	m, err := f.ReadMasked(sha, SizeThumb, []imaging.RelBox{{X: 0, Y: 0, W: 0.5, H: 0.5}})
	if err != nil {
		t.Fatal(err)
	}
	detail := func(b []byte) int {
		im, err := jpeg.Decode(bytes.NewReader(b))
		if err != nil || max(im.Bounds().Dx(), im.Bounds().Dy()) != ThumbSize {
			t.Fatalf("ảnh cỡ nhỏ: %v", err)
		}
		sum := 0
		for y := 130; y < 170; y++ {
			for x := 10; x < 230; x++ {
				a, _, _, _ := im.At(x, y).RGBA()
				b, _, _, _ := im.At(x+1, y).RGBA()
				sum += abs(int(a>>8) - int(b>>8))
			}
		}
		return sum
	}
	if dm, dp := detail(m), detail(thumb); dm*4 > dp {
		t.Fatalf("vùng che vẫn còn chi tiết: %d so với %d", dm, dp)
	}
	f.DeletePhoto(sha)
	if _, err := f.ReadThumb(sha); err == nil {
		t.Fatal("xoá ảnh: ảnh nhỏ cũng phải mất")
	}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
