package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"vuathau/backend/internal/model"
)

// ErrLastPhoto: hồ sơ chỉ còn 1 ảnh, không xoá (muốn bỏ cả hồ sơ thì từ chối).
var ErrLastPhoto = errors.New("last photo")

// RemoveResult: kết quả admin xoá 1 ảnh.
type RemoveResult struct {
	Photo     *model.Photo
	Status    string // trạng thái hồ sơ lúc xoá
	OldAmount int64
	NewAmount int64
	Left      int // số ảnh còn lại
}

// RemovePrice: tính lại tiền sau khi xoá. before: bộ ảnh trước khi xoá, rest: còn lại.
// Trả set=false để giữ nguyên tiền (hồ sơ đã chi, tiền đang sửa tay...).
type RemovePrice func(status string, amount int64, before, rest []model.Photo) (newAmount int64, set bool, err error)

func listTx(ctx context.Context, tx pgx.Tx, houseID int64) ([]model.Photo, error) {
	rows, err := tx.Query(ctx, `SELECT `+photoCols+` FROM photos WHERE house_id = $1 ORDER BY id`, houseID)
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

// AdminRemove: admin xoá ảnh photoID khỏi hồ sơ houseID. Trong 1 giao dịch: khoá dòng hồ sơ (kế toán không chi giữa
// chừng), xoá ảnh, ghi photo_removed, tính lại tiền theo price. Không xoá file ảnh.
func (r *photoRepository) AdminRemove(ctx context.Context, houseID, photoID, by int64, reason string, price RemovePrice) (*RemoveResult, error) {
	res := &RemoveResult{}
	err := inTx(ctx, r.db.Begin, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT status, amount FROM houses WHERE id = $1 FOR UPDATE`, houseID).Scan(&res.Status, &res.OldAmount)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		before, err := listTx(ctx, tx, houseID)
		if err != nil {
			return err
		}
		rest := make([]model.Photo, 0, len(before))
		for i := range before {
			if before[i].ID == photoID {
				res.Photo = &before[i]
			} else {
				rest = append(rest, before[i])
			}
		}
		if res.Photo == nil {
			return ErrNotFound
		}
		if len(rest) == 0 {
			return ErrLastPhoto
		}
		if _, err := tx.Exec(ctx, `DELETE FROM photos WHERE id = $1 AND house_id = $2`, photoID, houseID); err != nil {
			return err
		}
		var byID *int64
		if by > 0 {
			byID = &by
		}
		if _, err := tx.Exec(ctx, `INSERT INTO photo_removed (house_id, photo_id, sha256, reason, removed_by) VALUES ($1, $2, $3, $4, $5)`,
			houseID, photoID, res.Photo.SHA256, reason, byID); err != nil {
			return err
		}
		res.Left, res.NewAmount = len(rest), res.OldAmount
		amount, set, err := price(res.Status, res.OldAmount, before, rest)
		if err != nil {
			return err
		}
		if set && amount != res.OldAmount {
			if _, err := tx.Exec(ctx, `UPDATE houses SET amount = $2 WHERE id = $1`, houseID, amount); err != nil {
				return err
			}
			res.NewAmount = amount
		}
		return nil
	})
	return res, err
}

// RemovedSHA: ảnh (sha256) admin đã xoá vì không đạt: hồ sơ và lý do lần xoá gần nhất. houseID 0: chưa từng bị xoá.
func (r *photoRepository) RemovedSHA(ctx context.Context, sha string) (houseID int64, reason string, err error) {
	err = r.db.QueryRow(ctx, `SELECT house_id, reason FROM photo_removed WHERE sha256 = $1 ORDER BY id DESC LIMIT 1`, sha).Scan(&houseID, &reason)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, "", nil
	}
	return houseID, reason, err
}
