package imaging

import (
	"image"
	"image/color"
	"math/rand"
	"testing"
)

// scene: "ảnh chụp" giả 1920x1440 (nền chuyển màu + các khối như nhà cửa), cùng seed thì cùng cảnh.
func scene(seed int64) *image.RGBA {
	const w, h = 1920, 1440
	rnd := rand.New(rand.NewSource(seed))
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	dx, dy := rnd.Intn(5)-2, rnd.Intn(5)-2
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := uint8((x*dx + y*dy + 4*w) / 40 % 256)
			img.SetRGBA(x, y, color.RGBA{v, v, v, 255})
		}
	}
	for i := 0; i < 12; i++ {
		x0, y0 := rnd.Intn(w), rnd.Intn(h)
		x1, y1 := x0+100+rnd.Intn(600), y0+100+rnd.Intn(500)
		c := color.RGBA{uint8(rnd.Intn(256)), uint8(rnd.Intn(256)), uint8(rnd.Intn(256)), 255}
		fill(img, image.Rect(x0, y0, x1, y1), c)
	}
	return img
}

func fill(img *image.RGBA, r image.Rectangle, c color.RGBA) {
	r = r.Intersect(img.Bounds())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			img.SetRGBA(x, y, c)
		}
	}
}

// stamp: in "chữ" như app (dải tối 22% dưới đáy có chữ giờ / địa chỉ, mã ngẫu nhiên dọc 8% mép phải),
// mỗi seed một nội dung chữ khác.
func stamp(src *image.RGBA, seed int64) *image.RGBA {
	img := image.NewRGBA(src.Bounds())
	copy(img.Pix, src.Pix)
	b := img.Bounds()
	rnd := rand.New(rand.NewSource(seed))
	band := image.Rect(0, b.Dy()*78/100, b.Dx(), b.Dy())
	fill(img, band, color.RGBA{20, 20, 20, 255})
	for i := 0; i < 80; i++ {
		x, y := rnd.Intn(b.Dx()), band.Min.Y+rnd.Intn(band.Dy())
		fill(img, image.Rect(x, y, x+20+rnd.Intn(60), y+10+rnd.Intn(30)), color.RGBA{255, 255, 255, 255})
	}
	side := image.Rect(b.Dx()*92/100, 0, b.Dx(), band.Min.Y)
	for i := 0; i < 30; i++ {
		x, y := side.Min.X+rnd.Intn(side.Dx()), rnd.Intn(side.Dy())
		v := uint8(rnd.Intn(256))
		fill(img, image.Rect(x, y, x+40, y+80+rnd.Intn(200)), color.RGBA{v, v, 255 - v, 255})
	}
	return img
}

// jitter: chụp lại cùng khung hình sau vài giây: ánh sáng / nhiễu cảm biến lệch chút ít.
func jitter(src *image.RGBA, seed int64) *image.RGBA {
	img := image.NewRGBA(src.Bounds())
	rnd := rand.New(rand.NewSource(seed))
	for i := range src.Pix {
		if i%4 == 3 {
			img.Pix[i] = 255
			continue
		}
		v := int(src.Pix[i]) + rnd.Intn(9) - 4
		img.Pix[i] = uint8(min(255, max(0, v)))
	}
	return img
}

func TestSimHashIgnoresStamp(t *testing.T) {
	for seed := int64(1); seed <= 5; seed++ {
		base := scene(seed)
		a, b := stamp(base, 100+seed), stamp(jitter(base, 200+seed), 300+seed)
		if d := Hamming(SimHash(a), SimHash(b)); d > 4 {
			t.Errorf("cảnh %d: 2 ảnh gần giống (khác chữ in) khác %d bit, muốn <= 4", seed, d)
		}
		// dHash cả ảnh bị chữ in làm lệch (lý do có SimHash): HS-01234 khác 16 bit
		if d := Hamming(DHash(a), DHash(b)); d <= 6 {
			t.Errorf("cảnh %d: dHash cả ảnh chỉ khác %d bit, ảnh thử không giống ảnh thật có chữ in", seed, d)
		}
		other := stamp(scene(seed+50), 100+seed)
		if d := Hamming(SimHash(a), SimHash(other)); d < 10 {
			t.Errorf("cảnh %d: 2 ảnh khác nhau chỉ khác %d bit, muốn >= 10", seed, d)
		}
	}
}

func TestSimHashFormat(t *testing.T) {
	h := SimHash(scene(1))
	if len(h) != 16 {
		t.Fatalf("SimHash %q: muốn 16 ký tự hex", h)
	}
	if Hamming(h, h) != 0 {
		t.Fatal("cùng ảnh phải khác 0 bit")
	}
	img := stamp(scene(2), 7)
	if dh, sim := Hashes(img); dh != DHash(img) || sim != SimHash(img) {
		t.Fatalf("Hashes = (%s, %s), muốn (%s, %s)", dh, sim, DHash(img), SimHash(img))
	}
	// ảnh rất nhỏ vẫn băm được
	if s := SimHash(image.NewGray(image.Rect(0, 0, 5, 5))); len(s) != 16 {
		t.Fatalf("ảnh 5x5: %q", s)
	}
}
