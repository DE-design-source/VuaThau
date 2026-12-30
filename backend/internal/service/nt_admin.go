package service

import (
	"context"
	"errors"
	"sort"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/repository"
)

// NTAccountLog: 1 lần ghi nhật ký kèm tên dự án (trang chi tiết nhà thầu trên web, 30/12/2026).
type NTAccountLog struct {
	repository.NTLog
	ProjectName string `json:"project_name"`
}

// maxAccountLogs: trang chi tiết nhà thầu chỉ hiện các lần ghi nhật ký mới nhất.
const maxAccountLogs = 200

// Account: dự án nhà thầu tự đăng trong app và nhật ký (mới trước) của tài khoản uid, cho trang chi tiết nhà thầu
// (admin, người kiểm duyệt, thẩm định viên xem).
func (s *NTService) Account(ctx context.Context, uid int64) ([]repository.NTProject, []NTAccountLog, error) {
	ps, err := s.repo.Projects(ctx, uid, "")
	if err != nil {
		return nil, nil, err
	}
	s.covers(ps)
	logs := []NTAccountLog{}
	for _, p := range ps {
		ls, err := s.repo.Logs(ctx, p.ID)
		if err != nil {
			return nil, nil, err
		}
		for _, l := range ls {
			for j := range l.Media {
				s.sign(&l.Media[j])
			}
			logs = append(logs, NTAccountLog{NTLog: l, ProjectName: p.Name})
		}
	}
	sort.SliceStable(logs, func(i, j int) bool { return logs[i].TakenAt.After(logs[j].TakenAt) })
	if len(logs) > maxAccountLogs {
		logs = logs[:maxAccountLogs]
	}
	return ps, logs, nil
}

// viewable: ai xem được ảnh nhật ký của dự án id: chủ dự án, admin; người kiểm duyệt và thẩm định viên (chỉ xem,
// từ trang chi tiết nhà thầu).
func (s *NTService) viewable(ctx context.Context, u *model.User, id int64) error {
	if u.Role != model.RoleKiemDuyet && u.Role != model.RoleThamDinh {
		_, err := s.mine(ctx, u, id)
		return err
	}
	_, err := s.repo.Project(ctx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return fail(ErrNotFound, "Không tìm thấy dự án.")
	}
	return err
}
