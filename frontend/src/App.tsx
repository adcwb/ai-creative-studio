import { useEffect } from 'react'
import { createBrowserRouter, Navigate, Outlet, RouterProvider } from 'react-router-dom'
import { AuditLogsPage } from './admin/AuditLogsPage'
import { ConnectorsAdminPage } from './admin/ConnectorsAdminPage'
import { DepartmentsPage } from './admin/DepartmentsPage'
import { GroupsPage } from './admin/GroupsPage'
import { McpGatewayPage } from './admin/McpGatewayPage'
import { ModelsPage } from './admin/ModelsPage'
import { OrchestrationPage } from './admin/OrchestrationPage'
import { ProvidersPage } from './admin/ProvidersPage'
import { RolesPage } from './admin/RolesPage'
import { SkillsPage } from './admin/SkillsPage'
import { SlotsPage } from './admin/SlotsPage'
import { SystemConfigPage } from './admin/SystemConfigPage'
import { TasksPage } from './admin/TasksPage'
import { StudioButton } from './design-system/components/StudioButton'
import { StudioError } from './design-system/components/StudioError'
import { StudioSkeleton } from './design-system/components/StudioSkeleton'
import { StudioTheme } from './design-system/StudioTheme'
import { useI18n } from './i18n'
import { AuthPage } from './pages/AuthPage'
import { DocsPage } from './pages/DocsPage'
import { HomePage } from './pages/HomePage'
import { AdminShell } from './shells/AdminShell'
import { StudioRouteGuard } from './shells/StudioRouteGuard'
import { StudioShell } from './shells/StudioShell'
import { useSessionStore } from './stores/session'
import { AudioStudioPage } from './studios/audio/AudioStudioPage'
import { AvatarStudioPage } from './studios/avatar/AvatarStudioPage'
import { ObsCleanStagePage } from './studios/avatar/ObsCleanStagePage'
import { CanvasStudioPage } from './studios/canvas/CanvasStudioPage'
import { ConnectorsStudioPage } from './studios/connectors/ConnectorsStudioPage'
import { CopywritingStudioPage } from './studios/copywriting/CopywritingStudioPage'
import { DeliveryCenterPage } from './studios/delivery/DeliveryCenterPage'
import { DramaStudioPage } from './studios/drama/DramaStudioPage'
import { WorkflowsStudioPage } from './studios/workflows/WorkflowsStudioPage'
import { EditorStudioPage } from './studios/editor/EditorStudioPage'
import { ImageStudioPage } from './studios/image/ImageStudioPage'
import { StudioHomePage } from './studios/StudioPages'

export function RootSessionLoader() {
  const load = useSessionStore((state) => state.load)
  const expire = useSessionStore((state) => state.expire)

  useEffect(() => {
    void load()
    const handleExpired = () => expire()
    window.addEventListener('studio-session-expired', handleExpired)
    return () => window.removeEventListener('studio-session-expired', handleExpired)
  }, [expire, load])

  return <Outlet />
}

export function RequireAuth() {
  const { t } = useI18n()
  const status = useSessionStore((state) => state.status)
  const session = useSessionStore((state) => state.session)
  const error = useSessionStore((state) => state.error)
  const load = useSessionStore((state) => state.load)

  if (status === 'loading') {
    return (
      <div style={{ maxWidth: 520, margin: '120px auto', padding: 24 }}>
        <StudioSkeleton shape="card" rows={4} />
      </div>
    )
  }

  if (status === 'error') {
    return (
      <div style={{ maxWidth: 520, margin: '120px auto', padding: 24 }}>
        <StudioError
          error={error}
          action={
            <StudioButton variant="primary" onClick={() => void load()}>
              {t('重试')}
            </StudioButton>
          }
        />
      </div>
    )
  }

  if (!session?.authenticated) {
    return <Navigate to="/login" replace />
  }

  return <Outlet />
}

export { RequireAuth as AuthGate }

const router = createBrowserRouter([
  {
    element: <RootSessionLoader />,
    children: [
      { index: true, element: <HomePage /> },
      { path: '/docs', element: <DocsPage /> },
      { path: '/login', element: <AuthPage initialMode="login" /> },
      { path: '/register', element: <AuthPage initialMode="register" /> },
      { path: '/auth', element: <Navigate to="/login" replace /> },
      {
        element: <RequireAuth />,
        children: [
          {
            path: '/obs/live/:sessionId',
            element: (
              <StudioRouteGuard domain="avatar">
                <ObsCleanStagePage />
              </StudioRouteGuard>
            ),
          },
          {
            path: '/studio',
            element: <StudioShell />,
            children: [
              {
                index: true,
                element: (
                  <StudioRouteGuard domain="home">
                    <StudioHomePage />
                  </StudioRouteGuard>
                ),
              },
              {
                path: 'image',
                element: (
                  <StudioRouteGuard domain="image">
                    <ImageStudioPage />
                  </StudioRouteGuard>
                ),
              },
              {
                path: 'canvas',
                element: (
                  <StudioRouteGuard domain="canvas">
                    <CanvasStudioPage />
                  </StudioRouteGuard>
                ),
              },
              {
                path: 'drama',
                element: (
                  <StudioRouteGuard domain="drama">
                    <DramaStudioPage />
                  </StudioRouteGuard>
                ),
              },
              {
                path: 'editor',
                element: (
                  <StudioRouteGuard domain="editor">
                    <EditorStudioPage />
                  </StudioRouteGuard>
                ),
              },
              {
                path: 'audio',
                element: (
                  <StudioRouteGuard domain="audio">
                    <AudioStudioPage />
                  </StudioRouteGuard>
                ),
              },
              {
                path: 'copywriting',
                element: (
                  <StudioRouteGuard domain="copywriting">
                    <CopywritingStudioPage />
                  </StudioRouteGuard>
                ),
              },
              {
                path: 'workflows',
                element: (
                  <StudioRouteGuard domain="workflows">
                    <WorkflowsStudioPage />
                  </StudioRouteGuard>
                ),
              },
              {
                path: 'delivery',
                element: (
                  <StudioRouteGuard domain="delivery">
                    <DeliveryCenterPage />
                  </StudioRouteGuard>
                ),
              },
              {
                path: 'connectors',
                element: (
                  <StudioRouteGuard domain="connectors">
                    <ConnectorsStudioPage />
                  </StudioRouteGuard>
                ),
              },
              {
                path: 'avatar',
                element: (
                  <StudioRouteGuard domain="avatar">
                    <AvatarStudioPage />
                  </StudioRouteGuard>
                ),
              },
            ],
          },
          {
            path: '/admin',
            element: <AdminShell />,
            children: [
              { index: true, element: <Navigate to="/admin/iam/departments" replace /> },
              { path: 'iam/departments', element: <DepartmentsPage /> },
              { path: 'iam/groups', element: <GroupsPage /> },
              { path: 'iam/roles', element: <RolesPage /> },
              { path: 'catalog/providers', element: <ProvidersPage /> },
              { path: 'catalog/models', element: <ModelsPage /> },
              { path: 'catalog/slots', element: <SlotsPage /> },
              { path: 'agent/skills', element: <SkillsPage /> },
              { path: 'agent/mcp', element: <McpGatewayPage /> },
              { path: 'agent/orchestration', element: <OrchestrationPage /> },
              { path: 'agent/connectors', element: <ConnectorsAdminPage /> },
              { path: 'agent/douyin', element: <ConnectorsAdminPage /> },
              { path: 'ops/tasks', element: <TasksPage /> },
              { path: 'ops/audit', element: <AuditLogsPage /> },
              { path: 'system/config', element: <SystemConfigPage /> },
            ],
          },
        ],
      },
      { path: '*', element: <Navigate to="/" replace /> },
    ],
  },
])

export default function App() {
  return (
    <StudioTheme>
      <RouterProvider router={router} />
    </StudioTheme>
  )
}
