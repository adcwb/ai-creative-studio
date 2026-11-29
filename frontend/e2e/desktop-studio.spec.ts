import { expect, test, type Page } from '@playwright/test'

const ADMIN_SESSION = {
  authenticated: true,
  user: {
    id: 'usr_admin',
    username: 'admin',
    display_name: '系统管理员',
    email: 'admin@studio.corp',
    status: 'active',
    auth_provider: 'local',
    role_codes: ['super_admin'],
    group_ids: [],
    created_at: '2026-11-28T00:00:00Z',
  },
  permissions: [
    'menu:studio:home',
    'menu:studio:canvas',
    'menu:studio:drama',
    'menu:studio:editor',
    'menu:studio:audio',
    'menu:studio:avatar',
    'avatar:studio:full_control',
    'menu:admin:ops',
  ],
  data_scope: 5,
  is_super_admin: true,
  csrf_token: 'csrf_e2e',
  workspaces: [{ id: 'ws_e2e', name: 'E2E Workspace', kind: 'personal' }],
  registration_enabled: true,
  allowed_email_domains: ['studio.corp'],
}

async function mockStudioApis(page: Page) {
  await page.route('**/api/v1/**', async (route) => {
    const req = route.request()
    const url = new URL(req.url())
    const path = url.pathname
    const method = req.method().toUpperCase()

    if (path === '/api/v1/auth/session') {
      return route.fulfill({ json: ADMIN_SESSION })
    }
    if (path === '/api/v1/workspaces') {
      return route.fulfill({ json: { items: ADMIN_SESSION.workspaces } })
    }
    if (path === '/api/v1/catalog/slots') {
      return route.fulfill({ json: { items: [] } })
    }
    if (path === '/api/v1/assets') {
      return route.fulfill({ json: { items: [] } })
    }
    if (path === '/api/v1/agent/workflows') {
      return route.fulfill({ json: { items: [] } })
    }

    // Canvas APIs
    if (path === '/api/v1/canvas/boards' && method === 'GET') {
      return route.fulfill({
        json: {
          items: [
            {
              id: 'board_e2e',
              workspace_id: 'ws_e2e',
              owner_user_id: 'usr_admin',
              dept_id: 'dept_1',
              title: 'Desktop E2E Board',
              viewport_json: { x: 0, y: 0, zoom: 1 },
              created_at: '',
              updated_at: '',
            },
          ],
        },
      })
    }
    if (path === '/api/v1/canvas/boards/board_e2e' && method === 'GET') {
      return route.fulfill({
        json: {
          board: {
            id: 'board_e2e',
            workspace_id: 'ws_e2e',
            owner_user_id: 'usr_admin',
            dept_id: 'dept_1',
            title: 'Desktop E2E Board',
            viewport_json: { x: 0, y: 0, zoom: 1 },
            created_at: '',
            updated_at: '',
          },
          nodes: [
            {
              id: 'art_1',
              board_id: 'board_e2e',
              node_type: 'image_artboard',
              title: 'Hero Artboard',
              pos_x: 120,
              pos_y: 120,
              width: 280,
              height: 220,
              locked: false,
              data_json: { asset_name: 'hero.png' },
              created_at: '',
              updated_at: '',
            },
          ],
          edges: [],
        },
      })
    }
    if (path === '/api/v1/canvas/boards/board_e2e/nodes/art_1/inpaint' && method === 'POST') {
      return route.fulfill({ status: 201, json: { task_id: 'task_inpaint_e2e' } })
    }

    // Audio APIs
    if (path === '/api/v1/audio/voices' && method === 'GET') {
      return route.fulfill({
        json: {
          items: [
            {
              id: 'voice_corp_narrator',
              workspace_id: 'ws_e2e',
              owner_user_id: 'system',
              dept_id: 'dept_1',
              scope: 'company',
              name: '企业知性旁白',
              language: 'zh-CN',
              engine: 'cosyvoice',
              reference_duration_sec: 8,
              tags: ['旁白'],
              is_builtin: true,
              created_at: '',
              updated_at: '',
            },
          ],
        },
      })
    }
    if (path === '/api/v1/audio/dubbing' && method === 'GET') {
      return route.fulfill({
        json: {
          items: [
            {
              id: 'dub_e2e',
              workspace_id: 'ws_e2e',
              owner_user_id: 'usr_admin',
              title: 'E2E 配音脚本',
              lines_json: [
                {
                  id: 'line_e2e',
                  character_name: '旁白',
                  voice_id: 'voice_corp_narrator',
                  text: 'PC 桌面端富媒体交互验证。',
                  emotion: 'neutral',
                  speed: 1,
                  pause_ms: 200,
                },
              ],
              created_at: '',
              updated_at: '',
            },
          ],
        },
      })
    }
    if (path === '/api/v1/audio/transcripts' && method === 'GET') {
      return route.fulfill({ json: { items: [] } })
    }

    // Editor APIs
    const editorProj = {
      id: 'ed_e2e',
      workspace_id: 'ws_e2e',
      owner_user_id: 'usr_admin',
      dept_id: 'dept_1',
      title: 'E2E 快剪工程',
      fps: 25,
      width: 1920,
      height: 1080,
      ducking_json: { enabled: true, target_db: -14, attack_ms: 100, release_ms: 200 },
      tracks_json: [
        {
          id: 'tr_v',
          kind: 'video',
          name: '主视频轨',
          muted: false,
          clips: [
            {
              id: 'vc1',
              label: 'E2E 开场画面',
              media_url: 's3://studio/v.mp4',
              start_ms: 0,
              duration_ms: 4000,
              trim_in_ms: 0,
              trim_out_ms: 4000,
              volume: 1,
            },
          ],
        },
        { id: 'tr_vo', kind: 'voice', name: '配音轨', muted: false, clips: [] },
        { id: 'tr_bgm', kind: 'bgm', name: 'BGM 轨', muted: false, clips: [] },
        { id: 'tr_sub', kind: 'subtitle', name: '字幕轨', muted: false, clips: [] },
      ],
      created_at: '',
      updated_at: '',
    }
    if (path === '/api/v1/editor/projects' && method === 'GET') {
      return route.fulfill({ json: { items: [editorProj] } })
    }
    if (path === '/api/v1/editor/projects/ed_e2e') {
      return route.fulfill({ json: editorProj })
    }
    if (path === '/api/v1/editor/projects/ed_e2e/export/jianying') {
      return route.fulfill({
        status: 200,
        contentType: 'application/zip',
        body: Buffer.from([80, 75, 3, 4, 1, 2]),
      })
    }

    // Avatar APIs
    if (path === '/api/v1/avatars/profiles' && method === 'GET') {
      return route.fulfill({
        json: {
          items: [
            {
              id: 'av_e2e',
              workspace_id: 'ws_e2e',
              owner_user_id: 'usr_admin',
              name: '企业数字人主播',
              portrait_image_url: 's3://studio/host.png',
              voice_id: 'voice_corp_narrator',
              preferred_engine: 'musetalk_1_5',
              ai_watermark_required: true,
              status: 'ready',
              created_at: '',
              updated_at: '',
            },
          ],
        },
      })
    }
    if (path === '/api/v1/avatars/jobs' && method === 'GET') {
      return route.fulfill({ json: { items: [] } })
    }
    if (path === '/api/v1/avatars/live' && method === 'GET') {
      return route.fulfill({
        json: {
          items: [
            {
              id: 'live_1',
              workspace_id: 'ws_e2e',
              owner_user_id: 'usr_admin',
              avatar_profile_id: 'av_e2e',
              title: 'E2E 合规直播间',
              output_mode: 'obs_clean',
              state: 'script_cruise',
              script_queue: ['欢迎光临'],
              danmaku_queue: [],
              human_takeover_active: false,
              ai_watermark_applied: true,
              created_at: '',
              updated_at: '',
            },
          ],
        },
      })
    }
    if (path === '/api/v1/avatars/webrtc/signal' && method === 'POST') {
      return route.fulfill({
        json: {
          session_id: 'rtc_e2e',
          engine: 'flashhead_rtc',
          vad: 'silero_vad',
          sdp_answer: 'v=0\r\ns=rtc_e2e\r\n',
          barge_in_enabled: true,
          ai_watermark_applied: true,
        },
      })
    }

    return route.fulfill({ json: {} })
  })
}

test('PC desktop studios interactive workflows & OBS clean window', async ({ page }) => {
  await mockStudioApis(page)

  // 1. Canvas Studio: Mask Inpaint Modal
  await page.goto('/studio/canvas')
  await expect(page.getByText('Hero Artboard')).toBeVisible()
  await page.getByRole('button', { name: '局部重绘' }).click()
  await expect(page.getByTestId('inpaint-mask-canvas')).toBeVisible()
  await page.getByRole('button', { name: '提交局部重绘' }).click()
  await expect(page.getByText(/task_inpaint_e2e/)).toBeVisible()

  // 2. Audio Studio: Waveform Canvas + Push to Editor
  await page.goto('/studio/audio')
  await page.getByText('多角色台词合成台').click()
  await expect(page.getByTestId('audio-waveform-canvas')).toBeVisible()
  await page.getByRole('button', { name: '发送至快剪时间轴' }).click()
  await expect(page.getByText(/E2E 快剪工程/)).toBeVisible()

  // 3. Editor Studio: Live Preview Canvas + Jianying Zip export
  await page.goto('/studio/editor')
  await expect(page.getByTestId('editor-preview-canvas')).toBeVisible()
  await page.getByRole('button', { name: '导出剪映草稿包' }).click()
  await expect(page.getByText(/已生成剪映专业版草稿压缩包/)).toBeVisible()

  // 4. Avatar Studio + Chromeless OBS Clean Stage
  await page.goto('/studio/avatar')
  await page.getByText('WebRTC 全双工实时对话').click()
  await page.getByRole('button', { name: '发起 WebRTC 信令协商' }).click()
  await expect(page.getByText('已协商通道: rtc_e2e')).toBeVisible()

  await page.goto('/obs/live/live_1')
  await expect(page.getByTestId('obs-clean-canvas')).toBeVisible()
  await expect(page.getByText('AI GENERATED · COMPLIANCE WATERMARK')).toBeVisible()
})
