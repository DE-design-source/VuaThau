-- Vị trí CHỈ để hiện trên bản đồ của hồ sơ chưa có toạ độ (30/11/2026). Tách khỏi lat / lng vì toạ độ gần đúng mà đưa vào
-- lat / lng thì chặn chụp trùng và gộp công trình sẽ coi 2 nhà cùng đường là 1 (từ chối oan, sai tiền CTV).
-- map_src: 'anh' (toạ độ in trên ảnh / ảnh có GPS), 'dia_chi' (tra từ địa chỉ), 'khu_vuc' (chỉ tới phường / xã), rỗng: chưa có.
-- map_q: địa chỉ lúc tra (đổi địa chỉ thì tra lại); map_at: lúc tra gần nhất.
ALTER TABLE houses ADD COLUMN IF NOT EXISTS map_lat DOUBLE PRECISION;
ALTER TABLE houses ADD COLUMN IF NOT EXISTS map_lng DOUBLE PRECISION;
ALTER TABLE houses ADD COLUMN IF NOT EXISTS map_src TEXT NOT NULL DEFAULT '';
ALTER TABLE houses ADD COLUMN IF NOT EXISTS map_q TEXT NOT NULL DEFAULT '';
ALTER TABLE houses ADD COLUMN IF NOT EXISTS map_at TIMESTAMPTZ;
