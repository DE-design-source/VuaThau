package tests

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"math/rand/v2"
	"net/http"
	"slices"
	"testing"
)

// stamped: ảnh b in thêm chữ như camera app (dải giờ / địa chỉ 22% dưới đáy, mã ngẫu nhiên dọc 8% mép phải),
// mỗi seed một nội dung chữ khác: 2 ảnh cùng khung hình chụp cách nhau vài giây.
func stamped(t *testing.T, b []byte, seed uint64) []byte {
	t.Helper()
	src, err := jpeg.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	r := src.Bounds()
	img := image.NewRGBA(r)
	draw.Draw(img, r, src, r.Min, draw.Src)
	rnd := rand.New(rand.NewPCG(seed, seed*3+1))
	paint := func(rc image.Rectangle, c color.Color) {
		draw.Draw(img, rc.Intersect(r), &image.Uniform{C: c}, image.Point{}, draw.Src)
	}
	band := image.Rect(0, r.Dy()*78/100, r.Dx(), r.Dy())
	paint(band, color.Black)
	for i := 0; i < 80; i++ {
		x, y := rnd.IntN(r.Dx()), band.Min.Y+rnd.IntN(band.Dy())
		paint(image.Rect(x, y, x+20+rnd.IntN(60), y+10+rnd.IntN(30)), color.White)
	}
	for i := 0; i < 30; i++ {
		x, y := r.Dx()*92/100+rnd.IntN(r.Dx()*8/100), rnd.IntN(band.Min.Y)
		v := uint8(rnd.IntN(256))
		paint(image.Rect(x, y, x+40, y+80+rnd.IntN(200)), color.RGBA{v, v, 255 - v, 255})
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// Không nhận 2 ảnh quá giống nhau trong cùng hồ sơ (HS-01234: chụp lại cùng khung hình, chỉ khác chữ in).
func TestAnhGanGiongTrongHoSo(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV chụp 2 lần")

	base := bigPhoto(t, 9800)
	first, again := stamped(t, base, 1), stamped(t, base, 2)
	other := stamped(t, photo(t, 9801), 3)

	// ảnh đầu đã kiểm lúc chụp (dùng lại băm trong bộ nhớ lúc nộp), ảnh chụp lại thì chưa (giải nén lúc nộp)
	r := e.upload(t, "/api/v1/photos/check", ctv.AccessToken, "file", [][]byte{first}, map[string]string{"meta": cameraMeta(1, 10.61)[1 : len(cameraMeta(1, 10.61))-1]})
	expectStatus(t, r, http.StatusOK)

	r = e.upload(t, "/api/v1/houses", ctv.AccessToken, "files", [][]byte{first, again, other}, map[string]string{"meta": cameraMeta(3, 10.61)})
	expectStatus(t, r, http.StatusCreated)
	var up uploadRes
	decodeData(t, r, &up)
	want := []string{"anh-2.jpg: ảnh gần giống ảnh 01 đã có trong hồ sơ, chụp góc khác"}
	if !slices.Equal(up.Messages, want) {
		t.Fatalf("nộp cùng lượt: báo %q, muốn %q", up.Messages, want)
	}
	hid := *up.HouseID
	if n := countPhotos(t, e, ctv, hid); n != 2 {
		t.Fatalf("hồ sơ nhận %d ảnh, muốn 2 (ảnh đầu + ảnh khác)", n)
	}

	// thêm ảnh sau: lại chụp cùng khung hình thì không nhận, ảnh khác thì nhận
	again2 := stamped(t, base, 4)
	other2 := stamped(t, photo(t, 9802), 5)
	r = e.upload(t, fmt.Sprintf("/api/v1/houses/%d/photos", hid), ctv.AccessToken, "files", [][]byte{other2, again2}, map[string]string{"meta": cameraMeta(2, 10.61)})
	expectStatus(t, r, http.StatusOK)
	decodeData(t, r, &up)
	want = []string{"anh-2.jpg: ảnh gần giống ảnh 01 đã có trong hồ sơ, chụp góc khác"}
	if up.Added != 1 || !slices.Equal(up.Messages, want) {
		t.Fatalf("thêm ảnh: nhận %d, báo %q", up.Added, up.Messages)
	}
	if n := countPhotos(t, e, ctv, hid); n != 3 {
		t.Fatalf("hồ sơ có %d ảnh, muốn 3", n)
	}

	// hồ sơ khác vẫn nộp được ảnh đó (so trùng giữa các hồ sơ giữ như cũ, chỉ gắn cờ)
	r = e.upload(t, "/api/v1/houses", ctv.AccessToken, "files", [][]byte{again}, map[string]string{"meta": cameraMeta(1, 10.62)})
	expectStatus(t, r, http.StatusCreated)
	decodeData(t, r, &up)
	if len(up.Messages) != 0 {
		t.Fatalf("hồ sơ khác: báo %q", up.Messages)
	}
}

func countPhotos(t *testing.T, e *testEnv, u authData, hid int64) int {
	t.Helper()
	var d struct {
		Photos []struct {
			ID int64 `json:"id"`
		} `json:"photos"`
	}
	decodeData(t, e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/houses/%d", hid), u.AccessToken, nil), &d)
	return len(d.Photos)
}
