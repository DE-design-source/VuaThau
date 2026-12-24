// Danh sách dự án cho sale (/sale/projects): địa chỉ, tỉnh, nhà thầu, giai đoạn, ảnh. Không có CTV, không có tiền.
// ?contractor=<khoá>&cname=<tên>: chỉ dự án của 1 nhà thầu (từ trang Nhà thầu).
import { Link, useSearchParams } from 'react-router-dom'
import usePage from '@/hooks/usePage'
import useDraft from '@/hooks/useDraft'
import useCfg from '@/hooks/useCfg'
import saleApi from '@/api/saleApi'
import { Cover, Empty, Filters, PageHead, PageState, Pager, Pill, Select } from '@/components/ui'
import { copyGmap, displayCompanyName, gmapUrl, hsId, vnDate } from '@/utils/format'

export default function SaleProjectsPage() {
  const [sp, setSp] = useSearchParams()
  const cur = {
    q: sp.get('q') || '',
    province: sp.get('province') || '',
    contractor: sp.get('contractor') || '',
    cname: sp.get('cname') || '',
    page: sp.get('page') || '',
  }
  const { data: d, err, busy, reload } = usePage(() => saleApi.projects(cur), [cur.q, cur.province, cur.contractor, cur.page])
  const cfg = useCfg()
  const [dr, setDr, dirty] = useDraft({ q: cur.q, province: cur.province })
  if (!d) return <PageState err={err} retry={reload} />
  const rows = d.rows || []
  const go = (patch) => {
    const next = { ...cur, page: '', ...patch }
    setSp(Object.fromEntries(Object.entries(next).filter(([, v]) => v)))
  }

  return (
    <section className="stack">
      <PageHead title="Dự án" sub={`${d.found} công trình`} />
      <Filters
        q={dr.q}
        onQ={(q) => setDr({ q })}
        placeholder="Tìm địa chỉ, nhà thầu, SĐT nhà thầu, mã dự án"
        onSubmit={() => (dirty ? go({ ...dr, q: dr.q.trim() }) : reload())}
        dirty={dirty}
        busy={busy}
        active={[cur.q, cur.province, cur.contractor].filter(Boolean).length}
        onClear={() => {
          setDr({ q: '', province: '' })
          setSp({})
        }}
      >
        <Select
          label="Tỉnh, thành"
          value={dr.province}
          onChange={(province) => setDr({ province })}
          options={[
            { value: '', label: 'Cả nước' },
            ...[...(cfg?.provinces || [])].sort((a, b) => a.name.localeCompare(b.name, 'vi')).map((p) => ({ value: p.code, label: p.name })),
          ]}
        />
      </Filters>
      {cur.contractor && (
        <div className="note tone-wait">
          Đang xem dự án của nhà thầu <b>{displayCompanyName(cur.cname) || (/^0\d{8,10}$/.test(cur.contractor) ? cur.contractor : 'đang chọn')}</b>.{' '}
          <a href="#tat-ca" onClick={(e) => (e.preventDefault(), go({ contractor: '', cname: '' }))}>
            Xem tất cả
          </a>
        </div>
      )}

      {rows.length ? (
        <div className="card table-wrap">
          <table className="table">
            <thead>
              <tr>
                <th>Dự án</th>
                <th>Tỉnh, thành</th>
                <th>Nhà thầu</th>
                <th>Giai đoạn</th>
                <th>Ngày chụp</th>
                <th>Vị trí</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((r) => (
                <tr key={r.id}>
                  <td>
                    <Link to={`/sale/projects/${r.id}`} className="row-link">
                      <Cover id={r.cover_id} />
                      <span>
                        <span className="id">{hsId(r.id)}</span> <Pill>{r.photos} ảnh</Pill>
                        <span className="d-block row-title">{r.address || <span className="muted">(chưa có địa chỉ)</span>}</span>
                      </span>
                    </Link>
                  </td>
                  <td>{r.province_name || '—'}</td>
                  <td>
                    {displayCompanyName(r.contractor_name) || <span className="muted">—</span>}
                    {r.contractor_phone && (
                      <a className="d-block mono" href={`tel:${r.contractor_phone}`}>
                        {r.contractor_phone}
                      </a>
                    )}
                  </td>
                  <td>
                    {r.stage || '—'}
                    {r.floors != null && <small className="muted d-block">{r.floors} tầng</small>}
                  </td>
                  <td className="mono">{vnDate(r.at)}</td>
                  <td>
                    {r.lat != null ? (
                      <>
                        <a href={gmapUrl(r.lat, r.lng)} target="_blank" rel="noreferrer">
                          Google Maps
                        </a>
                        <a className="d-block" href="#chep-toa-do" onClick={(e) => (e.preventDefault(), copyGmap(r.lat, r.lng))}>
                          Chép toạ độ
                        </a>
                      </>
                    ) : (
                      <span className="muted">—</span>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : (
        d.pending ? (
          <Empty title={`${hsId(d.pending)} chưa duyệt`} text="Duyệt xong mới hiện ở Dự án." />
        ) : (
          <Empty title="Không có dự án nào" text="Thử bỏ bớt bộ lọc." />
        )
      )}
      <Pager page={d.page} pages={d.pages} onGo={(p) => go({ page: p > 1 ? String(p) : '' })} />
    </section>
  )
}
