// Bản đồ công khai (/ban-do, góp ý 20/11/2026): người chưa đăng nhập xem công trình như sale nhưng không tên CTV,
// không SĐT, tiền, trạng thái duyệt. Ảnh đại diện đã che SĐT, tải qua link có chữ ký (không cần đăng nhập).
import { Link } from 'react-router-dom'
import usePage from '@/hooks/usePage'
import publicApi from '@/api/publicApi'
import { Kpi, PageState } from '@/components/ui'
import Explorer from '@/components/explore/Explorer'
import { cardProps, siteGmap, siteTip } from '@/utils/siteTip'
import { isStale } from '@/utils/format'

export default function PublicMapPage() {
  const { data: d, err, busy, reload } = usePage(() => publicApi.map({}), [])
  if (!d) return <PageState err={err} retry={reload} />
  const points = d.points || []
  const provinces = d.provinces || []
  const stale = d.stale_days || 30
  const name = Object.fromEntries(provinces.map((p) => [p.code, p.name]))

  return (
    <Explorer
      points={points}
      provinces={provinces}
      staleDays={stale}
      busy={busy}
      fitKey=""
      pop={(p) =>
        siteTip(p, { staleDays: stale, prov: name[p.province] }) +
        `<div class="site-pop-actions"><a href="/ban-do/${p.id}" data-to="/ban-do/${p.id}">Xem chi tiết</a><a href="${siteGmap(p)}" target="_blank" rel="noreferrer">Google Maps</a></div>`
      }
      card={(p) => ({ ...cardProps(p, { to: `/ban-do/${p.id}`, prov: name[p.province], staleDays: stale }), img: p.cover_url && `${p.cover_url}${p.cover_url.includes('?') ? '&' : '?'}size=thumb` })}
      ageColors
      hint="Địa chỉ, toạ độ / link Google Maps…"
      footer={({ sites, total }) => (
        <>
          <div className="kpis ex-kpis">
            <Kpi label="Công trình" value={total} sub="đang hiện trong danh sách" />
            <Kpi label="Cần cập nhật" value={sites.filter((p) => isStale(p.last_at || p.at, stale)).length} sub={`quá ${stale} ngày`} />
            <Kpi label="Tỉnh, thành có công trình" value={`${new Set(sites.map((p) => p.province).filter(Boolean)).size}/34`} />
          </div>
          <p className="muted">
            Xem thêm hồ sơ, nhà thầu, báo cáo: <Link to="/login">đăng nhập</Link>.
          </p>
        </>
      )}
    />
  )
}
