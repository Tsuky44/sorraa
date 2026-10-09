import { BrowserRouter, Route, Routes } from 'react-router'

import { Layout } from './layout/Layout'
import { AddPage } from './pages/AddPage'
import { LibraryPage } from './pages/LibraryPage'
import { MediaPage } from './pages/MediaPage'
import { NotFoundPage, SystemPage } from './pages/SystemPage'

export function App() {
  return (
    <BrowserRouter>
      <Routes>
        <Route element={<Layout />}>
          <Route index element={<LibraryPage />} />
          <Route path="add" element={<AddPage />} />
          <Route path="media/:mediaId" element={<MediaPage />} />
          <Route path="system" element={<SystemPage />} />
          <Route path="*" element={<NotFoundPage />} />
        </Route>
      </Routes>
    </BrowserRouter>
  )
}
