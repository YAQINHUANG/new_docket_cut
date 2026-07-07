import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import './index.css'
import App from './App.tsx'
import { initApiBaseFromStorage } from './api'

// 启动时从 localStorage 恢复 apiBase（L-11 原生壳跨域配置持久化，PWA 同源时为空无副作用）
initApiBaseFromStorage()

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App />
  </StrictMode>,
)
