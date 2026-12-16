// Bản đồ cho sale (/sale/map), kiểu Airbnb: ô tìm có gợi ý, lưới thẻ công trình có ảnh bên trái, bản đồ gom cụm bên phải.
// Bộ lọc dùng chung trang quản lý (components/explore/Explorer); sale mặc định chỉ thấy công trình đã xác minh (slide 89),
// không có ô Trạng thái thanh toán, không sắp xếp theo CTV. Sale thấy tên CTV để lọc; không thấy tiền.
// Phân quyền v0.5: máy chủ gửi thêm ctv_pins, customers CHỈ cho sale -> tab Cộng tác viên, Khách hàng như bản đồ quản lý.
// Thẩm định viên (và admin xem thử) cũng mở trang này: không có 2 lớp đó, chỉ tab Công trình.
import { useMemo } from 'react'
import { useSearchParams } from 'react-router-dom'
import usePage from '@/hooks/usePage'
import saleApi from '@/api/saleApi'
import dezonApi from '@/api/dezonApi'
import { Kpi, PageState } from '@/components/ui'
import Explorer from '@/components/explore/Explorer'
import { cardProps, siteGmap, siteTip } from '@/utils/siteTip'
import { isStale } from '@/utils/format'
import { privacyOn } from '@/utils/privacy' // đang ẩn: mọi tên CTV thành 1 chữ, không đếm được

export default function SaleMapPage() {
  const [sp, setSp] = useSearchParams()
  const cur = { ctv: sp.get('ctv') || '' } // xem riêng 1 CTV (lọc ở máy chủ)
  const { data: d, err, busy, reload } = usePage(() => saleApi.map(cur), [cur.ctv])
  const dz = usePage(() => dezonApi.projects({}), []) // lỗi: bỏ qua, chỉ thiếu lớp Dezon
  // điểm của sale không có mã CTV (máy chủ chỉ gửi tên): ô CTV lọc theo tên; bộ mẫu admin lưu mã CTV thì đổi mã -> tên
  const ctvNames = useMemo(() => Object.fromEntries((d?.ctvs || []).filter((c) => c.name).map((c) => [String(c.id), c.name])), [d])
  if (!d) return <PageState err={err} retry={reload} />
  const points = d.points || []
  const provinces = d.provinces || []
  const ctvs = d.ctvs || []
  const stale = d.stale_days || 30
  const name = Object.fromEntries(provinces.map((p) => [p.code, p.name]))
  const scopes = cur.ctv
    ? [{ key: 'ctv', id: cur.ctv, label: 'CTV', name: ctvs.find((c) => String(c.id) === cur.ctv)?.name || 'đang chọn', onClear: () => setSp(() => { const n = new URLSearchParams(window.location.search); n.delete('ctv'); return n }) }]
    : []

  return (
    <Explorer
      points={points}
      provinces={provinces}
      staleDays={stale}
      busy={busy}
      dezon={dz.data?.rows}
      scopes={scopes}
      fitKey={cur.ctv}
      role="sale"
      ctvNames={ctvNames}
      ctvPins={Array.isArray(d.ctv_pins) ? d.ctv_pins : undefined}
      customers={d.customers || []}
      pop={(p) =>
        siteTip(p, { staleDays: stale, prov: name[p.province] }) +
        `<div class="site-pop-actions"><a href="/sale/projects/${p.id}" data-to="/sale/projects/${p.id}">Xem dự án</a>` +
        `<a href="${siteGmap(p)}" target="_blank" rel="noreferrer">Google Maps</a></div>`
      }
      card={(p) => cardProps(p, { to: `/sale/projects/${p.id}`, prov: name[p.province], staleDays: stale })}
      footer={({ sites, dezon, total }) => ( // đếm từ đúng danh sách đang hiện, như bản đồ quản lý
        <div className="kpis ex-kpis">
          <Kpi
            label="Công trình"
            value={total}
            sub={[ctvs.find((c) => String(c.id) === cur.ctv)?.name, dezon && `${dezon} Dezon`].filter(Boolean).join(' · ') || 'đang hiện trong danh sách'}
          />
          <Kpi label="Cần cập nhật" value={sites.filter((p) => isStale(p.last_at || p.at, stale)).length} sub={`quá ${stale} ngày`} />
          <Kpi label="Tỉnh, thành có công trình" value={`${new Set(sites.map((p) => p.province).filter(Boolean)).size}/34`} />
          <Kpi label="Cộng tác viên đã chụp" value={privacyOn() ? '—' : new Set(sites.map((p) => p.ctv_name).filter(Boolean)).size} />
        </div>
      )}
    />
  )
}
