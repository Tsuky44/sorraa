import { BrowserRouter, Route, Routes } from 'react-router'

import { Layout } from './layout/Layout'
import { ActivityPage } from './pages/ActivityPage'
import { AddPage } from './pages/AddPage'
import { CalendarPage } from './pages/CalendarPage'
import { ExistingFoldersPage } from './pages/ExistingFoldersPage'
import { LibraryPage } from './pages/LibraryPage'
import { MaintenancePage } from './pages/MaintenancePage'
import { MediaPage } from './pages/MediaPage'
import { SettingsPage } from './pages/SettingsPage'
import { NotFoundPage, SystemPage } from './pages/SystemPage'
import { WantedPage } from './pages/WantedPage'

export function App() {
  return (
    <BrowserRouter>
      <Routes>
        <Route element={<Layout />}>
          <Route index element={<LibraryPage />} />
          <Route path="add" element={<AddPage />} />
          <Route path="media/:mediaId" element={<MediaPage />} />
          <Route path="calendar" element={<CalendarPage />} />
          <Route path="wanted" element={<WantedPage />} />
          <Route path="activity" element={<ActivityPage />} />
          <Route path="settings/:section?" element={<SettingsPage />} />
          <Route path="root-folders/:rootFolderId/import" element={<ExistingFoldersPage />} />
          <Route path="maintenance" element={<MaintenancePage />} />
          <Route path="system" element={<SystemPage />} />
          <Route path="*" element={<NotFoundPage />} />
        </Route>
      </Routes>
    </BrowserRouter>
  )
}
