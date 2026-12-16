// Đăng nhập web quản lý: admin, kế toán, sale, thẩm định viên, người kiểm duyệt. CTV dùng app điện thoại.
import { createAsyncThunk, createSlice } from '@reduxjs/toolkit'
import authApi from '@/api/authApi'
import userApi from '@/api/userApi'
import storageService from '@/services/storageService'

export const STAFF_HOME = { admin: '/queue', ketoan: '/accounting', sale: '/sale/map', thamdinh: '/houses', kiemduyet: '/queue' }

export const CTV_REFUSED = 'Tài khoản cộng tác viên dùng app điện thoại. Web này dành cho admin, kế toán, sale, người kiểm duyệt và thẩm định viên.'

// Ô đăng nhập đã chọn (as): thẩm định viên vào bằng ô Thẩm định, admin / kế toán / sale / người kiểm duyệt bằng ô Quản lý
export const WRONG_TILE = {
  thamdinh: 'Tài khoản này không phải thẩm định viên. Chọn ô "Quản lý" để đăng nhập.',
  staff: 'Tài khoản thẩm định viên: chọn ô "Thẩm định" để đăng nhập.',
}

export const login = createAsyncThunk('auth/login', async ({ login, password, as }, { rejectWithValue }) => {
  try {
    const { data } = await authApi.login({ login, password })
    if (!data?.access_token) return rejectWithValue('Chưa đăng nhập được, thử lại nhé.')
    if (!STAFF_HOME[data.user?.role]) return rejectWithValue(CTV_REFUSED)
    const isTd = data.user.role === 'thamdinh'
    if (as === 'thamdinh' && !isTd) return rejectWithValue(WRONG_TILE.thamdinh)
    if (as === 'staff' && isTd) return rejectWithValue(WRONG_TILE.staff)
    return { token: data.access_token, user: data.user }
  } catch (err) {
    return rejectWithValue(err.message)
  }
})

/** Ô Thẩm định: CTV có quyền thẩm định vào web quản lý bằng SĐT (slide 16/12/2026). Web gửi X-Web-Role nên máy chủ coi là thẩm định viên. */
export const phoneLogin = createAsyncThunk('auth/phoneLogin', async ({ phone }, { rejectWithValue }) => {
  try {
    const { data } = await authApi.phone({ phone, as: 'thamdinh' })
    if (!data?.access_token || !data.user?.appraiser) return rejectWithValue(WRONG_TILE.thamdinh)
    return { token: data.access_token, user: { ...data.user, role: 'thamdinh' } }
  } catch (err) {
    return rejectWithValue(err.message)
  }
})

export const fetchMe = createAsyncThunk('auth/fetchMe', async (_, { rejectWithValue }) => {
  try {
    const { data } = await userApi.getMe()
    if (!STAFF_HOME[data?.user?.role]) return rejectWithValue(CTV_REFUSED)
    // todo: số việc chờ (hồ sơ chờ duyệt / CTV chờ thanh toán) cho số trên thanh bên
    return { ...data.user, todo: data.todo || 0 }
  } catch (err) {
    return rejectWithValue(err.message)
  }
})

/** Đếm lại số việc chờ (số trên thanh bên): sau đăng nhập, sau mỗi thao tác. Lỗi thì giữ số cũ, không báo. */
export const refreshTodo = createAsyncThunk('auth/refreshTodo', async () => (await userApi.getMe()).data, {
  condition: (_, { getState }) => ['admin', 'ketoan', 'kiemduyet'].includes(getState().auth.user?.role),
})

const authSlice = createSlice({
  name: 'auth',
  initialState: {
    user: null,
    token: storageService.getToken(), // lưu lại qua store.subscribe (store.js)
    status: 'idle', // idle | loading | succeeded | failed
    error: null,
  },
  reducers: {
    logout(state) {
      state.user = null
      state.token = null
      state.status = 'idle'
      state.error = null
    },
    /** Đổi mật khẩu: máy chủ trả access_token mới, token cũ hết hiệu lực. */
    renewToken(state, action) {
      state.token = action.payload
    },
    clearAuthError(state) {
      state.error = null
    },
  },
  extraReducers: (b) => {
    b.addCase(login.pending, (s) => {
      s.status = 'loading'
      s.error = null
    })
      .addCase(login.fulfilled, (s, a) => {
        s.status = 'succeeded'
        s.user = a.payload.user
        s.token = a.payload.token
      })
      .addCase(phoneLogin.fulfilled, (s, a) => {
        s.status = 'succeeded'
        s.error = null
        s.user = a.payload.user
        s.token = a.payload.token
      })
      .addCase(login.rejected, (s, a) => {
        s.status = 'failed'
        s.error = a.payload ?? a.error.message
      })
      .addCase(fetchMe.fulfilled, (s, a) => {
        s.status = 'succeeded'
        s.user = a.payload
      })
      .addCase(refreshTodo.fulfilled, (s, a) => {
        if (s.user && s.user.id === a.payload?.user?.id) s.user.todo = a.payload.todo || 0
      })
      .addCase(fetchMe.rejected, (s, a) => {
        s.status = 'failed'
        s.error = a.payload ?? a.error.message
        // Token của CTV (vd lưu từ trước): không cho dùng web
        if (a.payload === CTV_REFUSED) {
          s.token = null
          s.user = null
        }
      })
  },
})

export const { logout, renewToken, clearAuthError } = authSlice.actions
export const selectAuth = (state) => state.auth
export const selectToken = (state) => state.auth.token
export default authSlice.reducer
