package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
	"time"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/repository"
)

// Video công trình. Từ 29/12/2026 bỏ hẳn video: không nhận video mới (app, admin, Messenger, nhật ký nhà thầu),
// không cộng tiền video cho hồ sơ mới. Video đã có của hồ sơ cũ vẫn xem được (link có chữ ký) và xoá được;
// tiền hồ sơ đã gửi giữ nguyên (giá chép vào hồ sơ lúc gửi duyệt).

// VideoOffMsg: câu trả khi app (bản cũ) còn gửi video.
const VideoOffMsg = "không nhận video nữa, chỉ nhận ảnh"

const (
	MaxVideoBytes = 200 << 20
	videoLinkTTL  = 12 * time.Hour
)

// VideoPart: 1 video gửi lên (đọc dần từ multipart, không giữ cả file trong RAM).
type VideoPart struct {
	Name, Mime string
	Body       io.Reader
}

var videoExt = map[string]string{".mp4": "video/mp4", ".m4v": "video/mp4", ".mov": "video/quicktime", ".webm": "video/webm",
	".3gp": "video/3gpp", ".mkv": "video/x-matroska"}

// videoMime: kiểu video theo header / đuôi file; "" nếu không phải video.
func videoMime(name, mime string) string {
	mime = strings.ToLower(strings.TrimSpace(strings.Split(mime, ";")[0]))
	if strings.HasPrefix(mime, "video/") {
		return mime
	}
	return videoExt[strings.ToLower(path.Ext(name))]
}

func newMediaKey(k string) []byte {
	if k != "" {
		return []byte("video:" + k)
	}
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return b
}

func (s *houseService) videoSig(id, exp int64) string {
	m := hmac.New(sha256.New, s.mediaKey)
	fmt.Fprintf(m, "%d.%d", id, exp)
	return hex.EncodeToString(m.Sum(nil))[:32]
}

// withSrc: gắn link xem có chữ ký (hết hạn sau 12-13 giờ; làm tròn theo giờ để trình duyệt dùng lại bộ nhớ đệm).
func (s *houseService) withSrc(vs []model.Video) []model.Video {
	exp := s.now().Add(videoLinkTTL).Truncate(time.Hour).Add(time.Hour).Unix()
	for i := range vs {
		vs[i].Src = fmt.Sprintf("/api/v1/videos/%d?e=%d&s=%s", vs[i].ID, exp, s.videoSig(vs[i].ID, exp))
	}
	return vs
}

// saveVideo: lưu 1 video vào hồ sơ. Trả câu báo nếu không nhận.
// draft: CTV gửi từ app (hồ sơ phải còn nháp / bị trả lại, kiểm lúc ghi); false: nhập từ Messenger.
// dropVideos: đọc bỏ mọi video gửi lên. Trả thành công (200) để app bản cũ không gửi lại mãi; hồ sơ, tiền giữ nguyên.
func dropVideos(id int64, next func() (*VideoPart, error)) (*UploadResult, error) {
	msgs := []string{}
	for {
		p, err := next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			break // app ngắt giữa chừng: không cần đọc tiếp
		}
		_, _ = io.Copy(io.Discard, p.Body)
		msgs = append(msgs, p.Name+": "+VideoOffMsg)
	}
	return &UploadResult{Message: "Không nhận video nữa, hồ sơ chỉ cần ảnh.", Messages: msgs, HouseID: ptr(id)}, nil
}

// AddVideos: CTV (app bản cũ) gửi video: kiểm quyền xem hồ sơ rồi đọc bỏ.
func (s *houseService) AddVideos(ctx context.Context, u *model.User, id int64, next func() (*VideoPart, error)) (*UploadResult, error) {
	if _, err := s.load(ctx, u, id); err != nil {
		return nil, err
	}
	return dropVideos(id, next)
}

// AdminAddVideos: admin gửi video: đọc bỏ như AddVideos.
func (s *houseService) AdminAddVideos(ctx context.Context, by *model.User, id int64, next func() (*VideoPart, error)) (*UploadResult, error) {
	if _, err := s.load(ctx, by, id); err != nil {
		return nil, err
	}
	return dropVideos(id, next)
}

func (s *houseService) DeleteVideo(ctx context.Context, u *model.User, id, vid int64) (string, error) {
	h, err := s.load(ctx, u, id)
	if err != nil {
		return "", err
	}
	const locked = "Hồ sơ đang được duyệt, không xoá video được."
	sent, err := s.mediaGate(u, h, locked)
	if err != nil {
		return "", err
	}
	var old int64
	if sent {
		if old, err = s.autoPrice(ctx, h); err != nil {
			return "", err
		}
	}
	v, err := s.photos.DeleteVideoDraft(ctx, vid, id)
	if errors.Is(err, repository.ErrNotFound) {
		return "", fail(ErrNotFound, "Không tìm thấy video.")
	}
	if errors.Is(err, repository.ErrNotEditable) {
		return "", s.lockedErr(h, locked)
	}
	if err != nil {
		return "", err
	}
	s.dropVideo(ctx, v.SHA256)
	if sent {
		if money := s.afterSentEdit(ctx, u, h, old, fmt.Sprintf("Xoá 1 video (mã video %d)", vid)); money != "" {
			return "Đã xoá video. Tiền hồ sơ" + strings.TrimPrefix(money, ", tiền") + ".", nil
		}
	}
	return "Đã xoá video.", nil
}

// dropVideo / dropPhoto: xoá file khi không còn hồ sơ / nhật ký nhà thầu nào dùng (chung thư mục theo sha256).
func (s *houseService) dropVideo(ctx context.Context, sha string) {
	if used, err := s.photos.FileInUse(ctx, sha); err == nil && !used {
		s.files.DeleteVideo(sha)
	}
}

func (s *houseService) dropPhoto(ctx context.Context, sha string) {
	if used, err := s.photos.FileInUse(ctx, sha); err == nil && !used {
		s.files.DeletePhoto(sha)
	}
}

// VideoFile: file video theo link có chữ ký (đúng chữ ký, chưa hết hạn).
func (s *houseService) VideoFile(ctx context.Context, vid int64, exp, sig string) (string, string, error) {
	e, err := strconv.ParseInt(exp, 10, 64)
	if err != nil || e < s.now().Unix() || !hmac.Equal([]byte(sig), []byte(s.videoSig(vid, e))) {
		return "", "", fail(ErrForbidden, "Link video đã hết hạn, tải lại trang.")
	}
	v, err := s.photos.Video(ctx, vid)
	if errors.Is(err, repository.ErrNotFound) {
		return "", "", fail(ErrNotFound, "Không tìm thấy video.")
	}
	if err != nil {
		return "", "", err
	}
	p, err := s.files.VideoPath(v.SHA256)
	return p, v.Mime, err
}
