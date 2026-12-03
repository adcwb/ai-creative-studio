import { expect, test, type Page } from '@playwright/test'
import { readFileSync } from 'node:fs'
import { PNG } from 'pngjs'

const heroImage = new PNG({ width: 640, height: 512 })
heroImage.data.fill(255)
const heroSrc = `data:image/png;base64,${PNG.sync.write(heroImage).toString('base64')}`
const previewVideo = readFileSync(new URL('../../docs/demo/synthetic-demo.mp4', import.meta.url))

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
    'menu:studio:image',
    'menu:studio:canvas',
    'menu:studio:drama',
    'menu:studio:editor',
    'menu:studio:audio',
    'menu:studio:avatar',
    'avatar:studio:full_control',
    'menu:admin:console',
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
  let directorTurns = 0
  await page.route('**/api/v1/**', async (route) => {
    const req = route.request()
    const url = new URL(req.url())
    const path = url.pathname
    const method = req.method().toUpperCase()

    if (path === '/api/v1/copilot/runs' && method === 'POST') {
      const request = req.postDataJSON()
      directorTurns++
      if (directorTurns === 2) expect(request.history_run_ids).toEqual(['director_e2e_1'])
      return route.fulfill({ json: {
        id: `director_e2e_${directorTurns}`, status: 'completed', studio_domain: 'image',
        workspace_id: 'ws_e2e', prompt: request.prompt,
        output_text: directorTurns === 1 ? '请选择海报画幅。' : '采用竖版海报构图。',
      } })
    }
    if (path === '/api/v1/media/editor-preview.mp4') {
      const range = /^bytes=(\d+)-(\d*)$/.exec(req.headers().range ?? '')
      const start = Number(range?.[1] ?? 0)
      const end = range?.[2] ? Math.min(Number(range[2]), previewVideo.length - 1) : previewVideo.length - 1
      const headers: Record<string, string> = {
        'Access-Control-Allow-Origin': 'http://127.0.0.1:4173',
        'Access-Control-Allow-Credentials': 'true',
        'Accept-Ranges': 'bytes',
      }
      if (range) headers['Content-Range'] = `bytes ${start}-${end}/${previewVideo.length}`
      return route.fulfill({ status: range ? 206 : 200, body: previewVideo.subarray(start, end + 1),
        contentType: 'video/mp4', headers })
    }
    if (path === '/api/v1/auth/session') {
      return route.fulfill({ json: ADMIN_SESSION })
    }
    if (path === '/api/v1/workspaces') {
      return route.fulfill({ json: { items: ADMIN_SESSION.workspaces } })
    }
    if (path === '/api/v1/tasks' && method === 'POST') {
      return route.fulfill({
        status: 201,
        json: {
          id: 'tsk_e2e_img',
          idempotency_key: 'e2e_1',
          user_id: 'usr_admin',
          dept_id: 'dept_1',
          workspace_id: 'ws_e2e',
          slot_code: 'canvas.image_hq',
          status: 'queued',
          priority: 0,
          payload_json: { params: { prompt: 'E2E Product Shot', aspect_ratio: '16:9', resolution: '1k' } },
          attempt: 0,
          max_attempts: 3,
          created_at: '',
          updated_at: '',
        },
      })
    }
    if (path === '/api/v1/catalog/slots') {
      return route.fulfill({
        json: {
          items: [
            {
              binding: {
                slot_code: 'canvas.image_hq',
                display_name: '图像生成主力',
                modality: 'image_generation',
                candidate_capability_ids: [],
                updated_at: '',
              },
              model_code: 'seedream-3.0',
              primary: {
                id: 'cap_img_e2e',
                model_id: 'm_e2e',
                modality: 'image_generation',
                enabled: true,
                capability_spec: {
                  modality: 'image',
                  aspectRatios: ['1:1', '16:9', '9:16', '4:3', '3:4'],
                  resolutions: ['1k', '2k'],
                  maxReferenceImages: 4,
                },
                created_at: '',
                updated_at: '',
              },
            },
          ],
        },
      })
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
              data_json: { asset_name: 'hero.png', asset_url: heroSrc },
              created_at: '',
              updated_at: '',
            },
            {
              id: 'prompt_1',
              board_id: 'board_e2e',
              node_type: 'prompt_generator',
              title: 'Prompt Node',
              pos_x: 560,
              pos_y: 120,
              width: 280,
              height: 220,
              locked: false,
              data_json: { prompt: 'A hero image' },
            },
          ],
          edges: [],
        },
      })
    }
    if (path === '/api/v1/canvas/boards/board_e2e/nodes/art_1/inpaint' && method === 'POST') {
      return route.fulfill({ status: 201, json: { task_id: 'task_inpaint_e2e' } })
    }
    if (path === '/api/v1/canvas/boards/board_e2e/edges' && method === 'POST') {
      return route.fulfill({ status: 201, json: { id: 'edge_e2e', ...route.request().postDataJSON() } })
    }
    if (path === '/api/v1/canvas/boards/board_e2e/edges/edge_e2e' && method === 'DELETE') {
      return route.fulfill({ json: { deleted: true } })
    }
    if (path === '/api/v1/canvas/boards/board_e2e/nodes' && method === 'POST') {
      return route.fulfill({
        status: 201,
        json: {
          id: 'note_e2e',
          board_id: 'board_e2e',
          node_type: 'sticky_note',
          title: '便签',
          pos_x: 160,
          pos_y: 160,
          width: 240,
          height: 160,
          locked: false,
          data_json: { text: '' },
          created_at: '',
          updated_at: '',
        },
      })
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

    // Drama APIs
    if (path === '/api/v1/drama/series' && method === 'GET') {
      return route.fulfill({
        json: {
          items: [
            {
              id: 'ser_e2e',
              workspace_id: 'ws_e2e',
              owner_user_id: 'usr_admin',
              dept_id: 'dept_1',
              title: 'E2E 漫剧系列',
              world_setting: '',
              style_guide: '',
              created_at: '',
              updated_at: '',
            },
          ],
        },
      })
    }
    if (path === '/api/v1/drama/series/ser_e2e' && method === 'GET') {
      return route.fulfill({
        json: {
          series: { id: 'ser_e2e', workspace_id: 'ws_e2e', owner_user_id: 'usr_admin', dept_id: 'dept_1', title: 'E2E 漫剧系列' },
          assets: [],
          episodes: [],
        },
      })
    }
    if (path === '/api/v1/drama/series/ser_e2e/generate-script' && method === 'POST') {
      return route.fulfill({
        status: 201,
        json: {
          episode: {
            id: 'ep_e2e_llm',
            series_id: 'ser_e2e',
            episode_number: 1,
            title: '第1集 · E2E 智能剧本',
            script_text: '林岚：启动全自动化分镜流。',
            paragraphs_json: [{ id: 'para_1', index: 1, speaker: '林岚', text: '启动全自动化分镜流。' }],
            created_at: '',
            updated_at: '',
          },
          assets: [],
          shots: [
            {
              id: 'shot_e2e_1',
              episode_id: 'ep_e2e_llm',
              sequence_no: 1,
              source_paragraph_id: 'para_1',
              title: 'E2E 自动分镜 1',
              ten_elements_json: {
                shot_size: '全景',
                camera_angle: '平视',
                camera_movement: '推进',
                subject_action: '角色环视指挥室',
                dialogue: '启动全自动化分镜流。',
                lighting: '冷白漫射',
                atmosphere: '科幻质感',
                sound_fx: '环境底噪',
                duration_sec: 4,
                aspect_ratio: '16:9',
              },
              pinned_assets_json: [],
              candidates_json: [],
              selected_candidate_id: '',
              status: 'draft',
              created_at: '',
              updated_at: '',
            },
          ],
          engine_source: 'eino_planner_fallback',
        },
      })
    }

    if (path === '/api/v1/drama/episodes/ep_e2e_llm/push-editor' && method === 'POST') {
      return route.fulfill({ status: 201, json: { editor_project_id: 'ed_e2e', clips_count: 1 } })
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
              media_url: '/api/v1/media/editor-preview.mp4',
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
    if (path === '/api/v1/editor/projects/ed_e2e/rough-cut' && method === 'POST') {
      return route.fulfill({ status: 201, json: { ...editorProj, id: 'ed_ai_rough_cut', title: 'E2E AI 粗剪' } })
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

    return route.fulfill({ json: { items: [] } })
  })
}

test('creates and deletes connections directly on the canvas', async ({ page }) => {
  await mockStudioApis(page)
  await page.goto('/studio/canvas')
  const output = page.locator('.react-flow__node[data-id="art_1"] .react-flow__handle.source')
  const input = page.locator('.react-flow__node[data-id="prompt_1"] .react-flow__handle.target')
  await expect(output).toBeVisible()
  await expect(input).toBeVisible()
  const from = (await output.boundingBox())!
  const to = (await input.boundingBox())!
  await page.mouse.move(from.x + from.width / 2, from.y + from.height / 2)
  await page.mouse.down()
  await page.mouse.move(to.x + to.width / 2, to.y + to.height / 2, { steps: 16 })
  await page.mouse.up()

  const edge = page.locator('.react-flow__edge[data-id="edge_e2e"]')
  await expect(edge).toBeVisible()
  await edge.press('Enter')
  await page.getByRole('button', { name: '删除所选连线' }).click()
  await expect(edge).toHaveCount(0)

  await page.getByRole('button', { name: '输出端口 · Hero Artboard' }).press('Enter')
  await page.getByRole('button', { name: '输入端口 · Prompt Node' }).press('Enter')
  await expect(edge).toBeVisible()
  await edge.press('Enter')
  await page.keyboard.press('Delete')
  await expect(edge).toHaveCount(0)
})

test('PC desktop studios interactive workflows & OBS clean window', async ({ page }) => {
  await mockStudioApis(page)

  // 1. Canvas Studio: Mask Inpaint Modal + Topbar LanguagePicker & Inspector checks
  await page.goto('/studio/canvas')
  const topbarBox = await page.locator('.studio-topbar').boundingBox()
  const pickerBox = await page.locator('.studio-topbar .language-picker').boundingBox()
  expect(topbarBox).toBeTruthy()
  expect(pickerBox).toBeTruthy()
  expect(pickerBox!.y).toBeGreaterThanOrEqual(topbarBox!.y)
  expect(pickerBox!.y + pickerBox!.height).toBeLessThanOrEqual(topbarBox!.y + topbarBox!.height)
  await expect(page.getByText('参数检查器', { exact: true })).toBeVisible()
  await expect(page.getByTestId('canvas-wire-bar')).toHaveCount(0)
  await expect(page.getByText('拖动节点端口连线')).toBeVisible()
  await expect(page.getByTestId('canvas-quick-add-dock')).toBeVisible()

  await expect(page.getByText('Hero Artboard')).toBeVisible()
  await page.getByRole('button', { name: '局部重绘' }).click()
  const mask = page.getByTestId('inpaint-mask-canvas')
  await expect(mask).toHaveAttribute('width', '640')
  await mask.click({ position: { x: 60, y: 60 } })
  await page.getByLabel('重绘提示词').fill('将杯沿改为银色')
  await page.getByRole('button', { name: '提交局部重绘' }).click()
  await expect(page.getByText(/task_inpaint_e2e/)).toBeVisible()

  // 1b. Dedicated Image Creation Studio
  await page.goto('/studio/image')
  await expect(page.getByText('图像创作工作台')).toBeVisible()
  await page.getByText('商业产品主视觉').click()
  await page.getByRole('button', { name: '生成图像' }).click()
  await expect(page.getByText('tsk_e2e_img')).toBeVisible()
  await page.getByText('AI 导演', { exact: true }).click()
  await page.getByLabel('导演指令').fill('请设计一张产品海报')
  await page.getByRole('button', { name: '发送给 AI 导演' }).click()
  await expect(page.getByText('请选择海报画幅。')).toBeVisible()
  await page.getByLabel('回复 AI 导演').fill('竖版')
  await page.getByRole('button', { name: '发送给 AI 导演' }).click()
  await expect(page.getByText('采用竖版海报构图。')).toBeVisible()

  // 2. Audio Studio: Waveform Canvas + Push to Editor
  await page.goto('/studio/audio')
  await page.getByText('多角色台词合成台').click()
  await expect(page.getByTestId('audio-waveform-canvas')).toBeVisible()
  await page.getByRole('button', { name: '发送至快剪时间轴' }).click()
  await expect(page.getByText(/E2E 快剪工程/)).toBeVisible()

  // 3. Editor Studio: Live Preview Canvas + Jianying Zip export
  await page.goto('/studio/editor')
  const editorVideo = page.locator('.studio-editor-viewport video')
  await expect(editorVideo).toBeVisible()
  await expect.poll(() => editorVideo.evaluate((video: HTMLVideoElement) => video.readyState)).toBeGreaterThanOrEqual(2)
  await page.getByRole('button', { name: '播放时间轴' }).click()
  await expect.poll(() => editorVideo.evaluate((video: HTMLVideoElement) => video.currentTime)).toBeGreaterThan(0.05)
  await page.getByRole('button', { name: '暂停预监' }).click()
  const playhead = page.getByRole('slider', { name: '时间轴播放指针' })
  await playhead.fill('3990')
  await page.getByRole('button', { name: '播放时间轴' }).click()
  await expect(playhead).toHaveValue('4000')
  await expect(page.getByRole('button', { name: '播放时间轴' })).toBeVisible()
  await expect(editorVideo).toBeVisible()
  await page.getByRole('button', { name: '导出剪映草稿包' }).click()
  await expect(page.getByText(/已生成剪映专业版草稿压缩包/)).toBeVisible()

  // 3b. Drama Studio: LLM Scene-to-Script & Auto-Storyboard
  await page.goto('/studio/drama')
  await expect(page.getByTestId('drama-llm-scene-card')).toBeVisible()
  await page.getByLabel('输入简单场景创意').fill('空间站深夜能源异常警报')
  await page.getByRole('button', { name: 'LLM 一键生成剧本与全套分镜' }).click()
  await expect(page.getByText('#1 E2E 自动分镜 1')).toBeVisible()
  await expect(page.getByRole('button', { name: /批量生成对白配音/ })).toBeEnabled()
  await page.getByRole('button', { name: '一键推送至剪辑台' }).click()
  await expect(page).toHaveURL(/\/studio\/editor\?project=ed_e2e$/)
  await page.getByRole('button', { name: '一键 AI 剪辑' }).click()
  await expect(page.getByText('AI 粗剪已保存，可播放预览')).toBeVisible()

  // 4. Avatar Studio + Chromeless OBS Clean Stage
  await page.goto('/studio/avatar')
  await page.getByText('WebRTC 全双工实时对话').click()
  await page.getByRole('button', { name: '发起 WebRTC 信令协商' }).click()
  await expect(page.getByText('已协商通道: rtc_e2e')).toBeVisible()

  await page.goto('/obs/live/live_1')
  await expect(page.getByTestId('obs-clean-canvas')).toBeVisible()
  await expect(page.getByText('AI GENERATED · COMPLIANCE WATERMARK')).toBeVisible()

  // 5. AdminShell Collapsible Tree Navigation
  await page.goto('/admin/catalog/providers')
  const opsGroup = page.getByTestId('admin-tree-group-ops')
  await expect(opsGroup).toHaveAttribute('aria-expanded', 'true')
  await opsGroup.click()
  await expect(opsGroup).toHaveAttribute('aria-expanded', 'false')
  await expect(page.getByText('用量台账与安全审计')).toBeHidden()
  await opsGroup.click()
  await expect(opsGroup).toHaveAttribute('aria-expanded', 'true')
  await expect(page.getByText('用量台账与安全审计')).toBeVisible()
})
