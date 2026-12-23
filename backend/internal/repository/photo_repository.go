package repository

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"vuathau/backend/internal/model"
)

// DHashRow: dHash 1 ảnh đã nộp (để tìm ảnh gần giống).
type DHashRow struct {
	HouseID int64
	DHash   string
}

type PhotoRepository interface {
	Insert(ctx context.Context, p *model.Photo) error
	// InsertDraft / DeleteDraft / InsertVideoDraft / DeleteVideoDraft: CTV thêm / xoá trên hồ sơ đang soạn,
	// khoá dòng hồ sơ + kiểm trạng thái, số tối đa trong cùng giao dịch (draft.go)
	InsertDraft(ctx context.Context, p *model.Photo, max int) error
	// DeleteDraft: minSent: hồ sơ đã gửi phải còn ít nhất bấy nhiêu ảnh (ErrTooFew)
	DeleteDraft(ctx context.Context, id, houseID int64, minSent int) (*model.Photo, error)
	InsertVideoDraft(ctx context.Context, v *model.Video, max int) error
	DeleteVideoDraft(ctx context.Context, id, houseID int64) (*model.Video, error)
	// HouseOfSHA: hồ sơ đầu tiên đã có ảnh trùng hệt (sha256), 0 nếu chưa có. Admin thêm được cùng file vào nhiều hồ sơ (056).
	HouseOfSHA(ctx context.Context, sha string) (int64, error)
	AllDHashes(ctx context.Context) ([]DHashRow, error)
	// SimHashes: sim_hash các ảnh của hồ sơ theo thứ tự id (như ListByHouse), "" = ảnh cũ chưa băm.
	SimHashes(ctx context.Context, houseID int64) ([]string, error)
	ListByHouse(ctx context.Context, houseID int64) ([]model.Photo, error)
	ListByHouses(ctx context.Context, houseIDs []int64) (map[int64][]model.Photo, error)
	Get(ctx context.Context, id int64) (*model.Photo, error)
	Delete(ctx context.Context, id, houseID int64) (*model.Photo, error)
	// AdminRemove / RemovedSHA: admin xoá ảnh không đạt (photo_remove.go)
	AdminRemove(ctx context.Context, houseID, photoID, by int64, reason string, price RemovePrice) (*RemoveResult, error)
	RemovedSHA(ctx context.Context, sha string) (houseID int64, reason string, err error)
	// FileInUse: file ảnh / video còn nơi nào dùng không (draft.go)
	FileInUse(ctx context.Context, sha string) (bool, error)
	Count(ctx context.Context, houseID int64) (int, error)
	// SetRotate: lưu góc xoay ảnh (0, 90, 180, 270) của ảnh thuộc hồ sơ houseID. Không thấy: ErrNotFound.
	SetRotate(ctx context.Context, houseID, id int64, deg int) error
	// SetPhoneMask: lưu vùng SĐT cần che (JSON, [] = không có).
	SetPhoneMask(ctx context.Context, id int64, mask []byte) error
	// SetMasks: lưu cả vùng SĐT và vùng chữ (1 lượt OCR)
	SetMasks(ctx context.Context, id int64, phone, text []byte) error
	// NoPhoneMask: ảnh chưa quét SĐT (mới nhất trước), kèm SĐT nhà thầu của hồ sơ.
	NoPhoneMask(ctx context.Context, limit int) ([]MaskTodo, error)
	// ApplyAI ghi kết quả AI đọc 1 ảnh (giờ in trên ảnh, địa chỉ, có phải công trình, toạ độ nếu còn trống).
	// cover nil: kết quả AI cũ không có điểm ảnh đại diện, giữ nguyên.
	ApplyAI(ctx context.Context, id int64, aiTime, addr string, isSite bool, lat, lng *float64, cover *int) error
	// NoCover: hồ sơ mới nhất (đã gửi, không bị từ chối, AI không đang đọc) còn ảnh chưa chấm điểm đại diện + các ảnh đó.
	NoCover(ctx context.Context, skip []int64, limit int) (int64, []CoverTodo, error)
	SetCover(ctx context.Context, id int64, score int) error

	CacheGet(ctx context.Context, shas []string) (map[string]json.RawMessage, error)
	CachePut(ctx context.Context, sha string, data json.RawMessage) error

	// Video công trình
	InsertVideo(ctx context.Context, v *model.Video) error
	HouseOfVideo(ctx context.Context, sha string) (int64, error)
	Videos(ctx context.Context, houseID int64) ([]model.Video, error)
	Video(ctx context.Context, id int64) (*model.Video, error)
	DeleteVideo(ctx context.Context, id, houseID int64) (*model.Video, error)
	InboxHouses(ctx context.Context) (map[string]int64, error)
	// FillAddress: ảnh không GPS mà chưa có địa chỉ (hoặc đang mang địa chỉ cũ old của hồ sơ) nhận địa chỉ addr
	// admin điền cho hồ sơ. Trả số ảnh đã điền.
	FillAddress(ctx context.Context, houseID int64, old, addr string) (int, error)
}

type photoRepository struct {
	db *pgxpool.Pool
}

func NewPhotoRepository(db *pgxpool.Pool) PhotoRepository {
	return &photoRepository{db: db}
}

const photoCols = `id, house_id, sha256, dhash, exif_time, ai_time, lat, lng, address, is_site, dup_of, mime, phone_mask, text_mask, cover_score, cover_at IS NOT NULL, rotate`

func scanPhoto(row pgx.Row) (*model.Photo, error) {
	var p model.Photo
	err := row.Scan(&p.ID, &p.HouseID, &p.SHA256, &p.DHash, &p.ExifTime, &p.AITime, &p.Lat, &p.Lng, &p.Address,
		&p.IsSite, &p.DupOf, &p.Mime, &p.PhoneMask, &p.TextMask, &p.CoverScore, &p.CoverScored, &p.Rotate)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if len(p.PhoneMask) > 2 {
		var boxes []json.RawMessage
		if json.Unmarshal(p.PhoneMask, &boxes) == nil {
			p.Masked = len(boxes)
		}
	}
	return &p, err
}

func (r *photoRepository) Insert(ctx context.Context, p *model.Photo) error {
	err := r.db.QueryRow(ctx, `INSERT INTO photos (house_id, sha256, dhash, exif_time, lat, lng, address, dup_of, mime, sim_hash)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING id`,
		p.HouseID, p.SHA256, p.DHash, p.ExifTime, p.Lat, p.Lng, p.Address, p.DupOf, p.Mime, p.SimHash).Scan(&p.ID)
	if pgErrCode(err) == pgUniqueViolation {
		return ErrDuplicate
	}
	return err
}

func (r *photoRepository) HouseOfSHA(ctx context.Context, sha string) (int64, error) {
	var id int64
	err := r.db.QueryRow(ctx, `SELECT house_id FROM photos WHERE sha256 = $1 ORDER BY id LIMIT 1`, sha).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

func (r *photoRepository) AllDHashes(ctx context.Context) ([]DHashRow, error) {
	rows, err := r.db.Query(ctx, `SELECT house_id, dhash FROM photos`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DHashRow{}
	for rows.Next() {
		var d DHashRow
		if err := rows.Scan(&d.HouseID, &d.DHash); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (r *photoRepository) SimHashes(ctx context.Context, houseID int64) ([]string, error) {
	rows, err := r.db.Query(ctx, `SELECT sim_hash FROM photos WHERE house_id = $1 ORDER BY id`, houseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func (r *photoRepository) list(ctx context.Context, q string, args ...any) ([]model.Photo, error) {
	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Photo{}
	for rows.Next() {
		p, err := scanPhoto(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

func (r *photoRepository) ListByHouse(ctx context.Context, houseID int64) ([]model.Photo, error) {
	return r.list(ctx, `SELECT `+photoCols+` FROM photos WHERE house_id = $1 ORDER BY id`, houseID)
}

func (r *photoRepository) ListByHouses(ctx context.Context, ids []int64) (map[int64][]model.Photo, error) {
	out := map[int64][]model.Photo{}
	if len(ids) == 0 {
		return out, nil
	}
	ps, err := r.list(ctx, `SELECT `+photoCols+` FROM photos WHERE house_id = ANY($1) ORDER BY id`, ids)
	for _, p := range ps {
		out[p.HouseID] = append(out[p.HouseID], p)
	}
	return out, err
}

func (r *photoRepository) Get(ctx context.Context, id int64) (*model.Photo, error) {
	return scanPhoto(r.db.QueryRow(ctx, `SELECT `+photoCols+` FROM photos WHERE id = $1`, id))
}

func (r *photoRepository) Delete(ctx context.Context, id, houseID int64) (*model.Photo, error) {
	return scanPhoto(r.db.QueryRow(ctx, `DELETE FROM photos WHERE id = $1 AND house_id = $2 RETURNING `+photoCols, id, houseID))
}

// MaskTodo: ảnh chờ quét SĐT.
type MaskTodo struct {
	ID              int64
	SHA256          string
	ContractorPhone string
}

func (r *photoRepository) SetRotate(ctx context.Context, houseID, id int64, deg int) error {
	tag, err := r.db.Exec(ctx, `UPDATE photos SET rotate = $3 WHERE id = $1 AND house_id = $2`, id, houseID, deg)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

func (r *photoRepository) SetPhoneMask(ctx context.Context, id int64, mask []byte) error {
	_, err := r.db.Exec(ctx, `UPDATE photos SET phone_mask = $2 WHERE id = $1`, id, mask)
	return err
}

func (r *photoRepository) SetMasks(ctx context.Context, id int64, phone, text []byte) error {
	_, err := r.db.Exec(ctx, `UPDATE photos SET phone_mask = $2, text_mask = $3 WHERE id = $1`, id, phone, text)
	return err
}

// NoPhoneMask: ảnh chưa quét SĐT hoặc chưa quét chữ (ảnh cũ trước migration 030), mới nhất trước.
func (r *photoRepository) NoPhoneMask(ctx context.Context, limit int) ([]MaskTodo, error) {
	rows, err := r.db.Query(ctx, `SELECT p.id, p.sha256, h.contractor_phone FROM photos p JOIN houses h ON h.id = p.house_id
		WHERE (p.phone_mask IS NULL OR p.text_mask IS NULL) AND h.ai_state <> 'dang_doc' ORDER BY p.id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MaskTodo{}
	for rows.Next() {
		var m MaskTodo
		if err := rows.Scan(&m.ID, &m.SHA256, &m.ContractorPhone); err != nil {
			return nil, err
		}
		m.SHA256 = strings.TrimSpace(m.SHA256)
		out = append(out, m)
	}
	return out, rows.Err()
}

func (r *photoRepository) Count(ctx context.Context, houseID int64) (int, error) {
	var n int
	err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM photos WHERE house_id = $1`, houseID).Scan(&n)
	return n, err
}

func (r *photoRepository) ApplyAI(ctx context.Context, id int64, aiTime, addr string, isSite bool, lat, lng *float64, cover *int) error {
	if cover != nil {
		c := max(0, min(*cover, 10))
		cover = &c
	}
	_, err := r.db.Exec(ctx, `UPDATE photos SET ai_time = $2, address = COALESCE(NULLIF($3, ''), address), is_site = $4,
		lat = COALESCE(lat, $5), lng = COALESCE(lng, $6), cover_score = COALESCE($7::smallint, cover_score),
		cover_at = CASE WHEN $7::smallint IS NULL THEN cover_at ELSE now() END WHERE id = $1`, id, aiTime, addr, isSite, lat, lng, cover)
	return err
}

// CoverTodo: 1 ảnh chưa chấm điểm đại diện.
type CoverTodo struct {
	ID     int64
	SHA256 string
}

func (r *photoRepository) NoCover(ctx context.Context, skip []int64, limit int) (int64, []CoverTodo, error) {
	rows, err := r.db.Query(ctx, `SELECT p.house_id, p.id, p.sha256 FROM photos p WHERE p.cover_at IS NULL AND p.house_id = (
			SELECT h.id FROM houses h WHERE `+saleVisible+` AND h.ai_state <> 'dang_doc' AND NOT (h.id = ANY($1))
				AND EXISTS (SELECT 1 FROM photos x WHERE x.house_id = h.id AND x.cover_at IS NULL)
			ORDER BY h.id DESC LIMIT 1)
		ORDER BY p.id LIMIT $2`, skip, limit)
	if err != nil {
		return 0, nil, err
	}
	defer rows.Close()
	var hid int64
	out := []CoverTodo{}
	for rows.Next() {
		var t CoverTodo
		if err := rows.Scan(&hid, &t.ID, &t.SHA256); err != nil {
			return 0, nil, err
		}
		t.SHA256 = strings.TrimSpace(t.SHA256)
		out = append(out, t)
	}
	return hid, out, rows.Err()
}

func (r *photoRepository) SetCover(ctx context.Context, id int64, score int) error {
	_, err := r.db.Exec(ctx, `UPDATE photos SET cover_score = $2, cover_at = now() WHERE id = $1`, id, max(0, min(score, 10)))
	return err
}

func (r *photoRepository) FillAddress(ctx context.Context, houseID int64, old, addr string) (int, error) {
	tag, err := r.db.Exec(ctx, `UPDATE photos SET address = $3 WHERE house_id = $1 AND lat IS NULL
		AND (COALESCE(address, '') = '' OR ($2 <> '' AND address = $2))`, houseID, old, addr)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

func (r *photoRepository) CacheGet(ctx context.Context, shas []string) (map[string]json.RawMessage, error) {
	out := map[string]json.RawMessage{}
	if len(shas) == 0 {
		return out, nil
	}
	rows, err := r.db.Query(ctx, `SELECT sha256, data FROM ai_cache WHERE sha256 = ANY($1)`, shas)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var s string
		var d []byte
		if err := rows.Scan(&s, &d); err != nil {
			return nil, err
		}
		out[s] = d
	}
	return out, rows.Err()
}

func (r *photoRepository) CachePut(ctx context.Context, sha string, data json.RawMessage) error {
	_, err := r.db.Exec(ctx, `INSERT INTO ai_cache (sha256, data) VALUES ($1, $2)
		ON CONFLICT (sha256) DO UPDATE SET data = EXCLUDED.data, at = NOW()`, sha, data)
	return err
}
