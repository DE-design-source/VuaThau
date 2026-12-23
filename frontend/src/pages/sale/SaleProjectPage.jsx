// Chi tiết 1 dự án cho sale (/sale/projects/:id): thông tin công trình, nhà thầu, vị trí, ảnh. Không có CTV, không có tiền.
// Phân quyền v0.5: sale (và admin) xem kết quả thẩm định (chỉ đọc); thẩm định viên mở từ bản đồ, bấm "Thẩm định" sang
// trang hồ sơ /houses/:id để chấm điểm.
import { Link, useParams } from 'react-router-dom'
import usePage from '@/hooks/usePage'
import useAuth from '@/hooks/useAuth'
import AppraisalsView from '@/pages/parts/AppraisalsView'
import saleApi from '@/api/saleApi'
import { BackLink, Button, Icon, PageHead, PageState, PhotoGrid } from '@/components/ui'
import { copyGmap, displayCompanyName, gmapUrl, hsId, vnDate } from '@/utils/format'

function Fact({ label, children }) {
  return (
    <div className="field">
      <span className="muted">{label}</span>
      <div>{children || <span className="muted">—</span>}</div>
    </div>
  )
}

export default function SaleProjectPage() {
  const { id } = useParams()
  const { data: p, err, reload } = usePage(() => saleApi.project(id), [id])
  const { role } = useAuth()
  const td = role === 'thamdinh'
  if (!p) return <PageState err={err} retry={reload} />
  // PhotoGrid đọc exif_time / lat / lng
  const ps = (p.photo_list || []).map((x) => ({ id: x.id, exif_time: x.time, lat: x.lat, lng: x.lng }))

  return (
    <section className="stack">
      <PageHead title={`Dự án ${hsId(p.id)}`} sub={p.address || '(chưa có địa chỉ)'}>
        {td ? (
          <>
            <BackLink className="btn btn-secondary" to="/sale/map">
              <Icon name="left" size={16} /> Bản đồ
            </BackLink>
            <Link className="btn btn-primary" to={`/houses/${p.id}`}>
              <Icon name="check" size={16} /> Thẩm định
            </Link>
          </>
        ) : (
          <BackLink className="btn btn-secondary" to="/sale/projects">
            <Icon name="left" size={16} /> Danh sách dự án
          </BackLink>
        )}
      </PageHead>
      <div className="card stack">
        <h2>Thông tin công trình</h2>
        <div className="grid-2 tight">
          <Fact label="Địa chỉ">{p.address}</Fact>
          <Fact label="Tỉnh, thành">{p.province_name}</Fact>
          <Fact label="Giai đoạn">{p.stage}</Fact>
          <Fact label="Số tầng">{p.floors != null ? String(p.floors) : ''}</Fact>
          <Fact label="Nhà thầu">{displayCompanyName(p.contractor_name)}</Fact>
          <Fact label="SĐT nhà thầu">
            {p.contractor_phone && (
              <a className="mono" href={`tel:${p.contractor_phone}`}>
                {p.contractor_phone}
              </a>
            )}
          </Fact>
          <Fact label="Ngày chụp">{vnDate(p.at)}</Fact>
          <Fact label="Vị trí">
            {p.lat != null && (
              <span className="row-wrap">
                <a className="btn btn-secondary" href={gmapUrl(p.lat, p.lng)} target="_blank" rel="noreferrer">
                  <Icon name="pin" size={16} /> Xem Google Maps
                </a>
                <Button variant="ghost" onClick={() => copyGmap(p.lat, p.lng)}>
                  Chép toạ độ
                </Button>
              </span>
            )}
          </Fact>
        </div>
      </div>
      {(role === 'sale' || role === 'admin') && <AppraisalsView id={p.id} hideEmpty />}
      <div className="card stack">
        <h2>Ảnh công trình ({ps.length})</h2>
        {ps.length ? <PhotoGrid ps={ps} checks={false} /> : <p className="muted">Chưa có ảnh.</p>}
      </div>
    </section>
  )
}
