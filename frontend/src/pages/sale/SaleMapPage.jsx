// Bản đồ cho sale (/sale/map), kiểu Airbnb: thanh tìm (Địa chỉ | Tỉnh thành | Cộng tác viên), lưới thẻ công trình
// có ảnh bên trái, bản đồ nhãn giai đoạn thi công bên phải. Sale thấy tên CTV để lọc; không thấy SĐT, tiền.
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
  const cur = { province: sp.get('province') || '', ctv: sp.get('ctv') || '' }
  const { data: d, err, busy, reload } = usePage(() => saleApi.map(cur), [cur.province, cur.ctv])
  const dz = usePage(() => dezonApi.projects({ province: cur.province }), [cur.province]) // lỗi: bỏ qua, chỉ thiếu lớp Dezon
  if (!d) return <PageState err={err} retry={reload} />
  const points = d.points || []
  const provinces = d.provinces || []
  const ctvs = d.ctvs || []
  const stale = d.stale_days || 30
  const name = Object.fromEntries(provinces.map((p) => [p.code, p.name]))
  const set = (patch) => {
    const next = { ...cur, ...patch }
    setSp(Object.fromEntries(Object.entries(next).filter(([, v]) => v)))
  }

  return (
    <Explorer
      points={points}
      provinces={provinces}
      staleDays={stale}
      busy={busy}
      dezon={cur.ctv ? undefined : dz.data?.rows} // Dezon không thuộc bộ lọc CTV
      fitKey={`${cur.province}|${cur.ctv}`}
      selectedProvince={cur.province}
      onProvince={(code) => set({ province: code === cur.province ? '' : code })}
      selects={[
        {
          key: 'province',
          label: 'Tỉnh thành',
          value: cur.province,
          onChange: (v) => set({ province: v }),
          options: [
            { value: '', label: 'Cả nước' },
            ...[...provinces].sort((a, b) => a.name.localeCompare(b.name, 'vi')).map((p) => ({ value: p.code, label: `${p.name} (${p.total + p.dezon})` })),
          ],
        },
        {
          key: 'ctv',
          label: 'Cộng tác viên',
          value: cur.ctv,
          onChange: (v) => set({ ctv: v }),
          options: [{ value: '', label: 'Tất cả' }, ...ctvs.map((c) => ({ value: String(c.id), label: `${c.name} (${c.total})` }))],
        },
      ]}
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
            sub={[name[cur.province], ctvs.find((c) => String(c.id) === cur.ctv)?.name, dezon && `${dezon} Dezon`].filter(Boolean).join(' · ') || 'đang hiện trong danh sách'}
          />
          <Kpi label="Cần cập nhật" value={sites.filter((p) => isStale(p.last_at || p.at, stale)).length} sub={`quá ${stale} ngày`} />
          <Kpi label="Tỉnh, thành có công trình" value={`${new Set(sites.map((p) => p.province).filter(Boolean)).size}/34`} />
          <Kpi label="Cộng tác viên đã chụp" value={privacyOn() ? '—' : new Set(sites.map((p) => p.ctv_name).filter(Boolean)).size} />
        </div>
      )}
    />
  )
}
