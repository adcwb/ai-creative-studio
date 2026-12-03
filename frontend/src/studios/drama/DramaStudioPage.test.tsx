import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter, Outlet, Route, Routes, useLocation, useNavigate } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { StudioTheme } from '../../design-system/StudioTheme'
import { cancelTask } from '../../services/catalog'
import { DramaStudioPage } from './DramaStudioPage'

function EditorDestination() {
  const location = useLocation()
  const navigate = useNavigate()
  return <><div>{location.pathname}{location.search}</div><button onClick={() => navigate(-1)}>返回漫剧工坊</button></>
}

function renderDramaPage(entry = '/studio/drama') {
  return render(
    <StudioTheme>
      <MemoryRouter initialEntries={[entry]}>
        <Routes>
          <Route element={<Outlet context={{ activeWorkspace: { id: 'ws_demo', name: 'Demo' } }} />}>
            <Route path="/studio/drama" element={<DramaStudioPage />} />
            <Route path="/studio/editor" element={<EditorDestination />} />
          </Route>
        </Routes>
      </MemoryRouter>
    </StudioTheme>,
  )
}

describe('DramaStudioPage', () => {
  const originalFetch = globalThis.fetch

  beforeEach(() => {
    vi.restoreAllMocks()
  })

  afterEach(() => {
    globalThis.fetch = originalFetch
  })

  it('links script paragraphs to 10-element shots, checks continuity, and pushes to Editor', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input)
      const method = (init?.method ?? 'GET').toUpperCase()

      if (url.endsWith('/api/v1/drama/series?workspace_id=ws_demo') && method === 'GET') {
        return Response.json({
          items: [
            {
              id: 'ser_1',
              workspace_id: 'ws_demo',
              owner_user_id: 'u1',
              dept_id: 'd1',
              title: '量子黎明',
              world_setting: '近未来科技科普',
              style_guide: '干净冷色调',
              created_at: '',
              updated_at: '',
            },
          ],
        })
      }
      if (url.endsWith('/api/v1/drama/series/ser_1') && method === 'PATCH') {
        const body = JSON.parse(String(init?.body ?? '{}')) as {
          world_setting?: string
          style_guide?: string
        }
        return Response.json({
          id: 'ser_1',
          workspace_id: 'ws_demo',
          owner_user_id: 'u1',
          dept_id: 'd1',
          title: '量子黎明',
          world_setting: body.world_setting ?? '',
          style_guide: body.style_guide ?? '',
          created_at: '',
          updated_at: '',
        })
      }
      if (url.endsWith('/api/v1/drama/series/ser_1') && method === 'GET') {
        return Response.json({
          series: {
            id: 'ser_1',
            workspace_id: 'ws_demo',
            owner_user_id: 'u1',
            dept_id: 'd1',
            title: '量子黎明',
            world_setting: '近未来科技科普',
            style_guide: '干净冷色调',
          },
          assets: [
            {
              id: 'asset_char_1',
              series_id: 'ser_1',
              kind: 'character',
              name: '林岚',
              description: '银灰科研外套',
              locked_version: 2,
              ref_image_urls: [],
              voice_id: 'voice_corp_narrator',
              style_tokens: [],
              created_at: '',
              updated_at: '',
            },
          ],
          episodes: [
            {
              id: 'ep_1',
              series_id: 'ser_1',
              episode_number: 1,
              title: '第1集 观测站启动',
              script_text: '林岚：欢迎来到空间站。\n\n旁白：镜头缓慢推入实验室。',
              paragraphs_json: [
                { id: 'para_1', index: 1, speaker: '林岚', text: '欢迎来到空间站。' },
                { id: 'para_2', index: 2, speaker: '旁白', text: '镜头缓慢推入实验室。' },
              ],
              created_at: '',
              updated_at: '',
            },
          ],
        })
      }
      if (url.endsWith('/api/v1/drama/episodes/ep_1/shots') && method === 'GET') {
        return Response.json({
          items: [
            {
              id: 'shot_1',
              episode_id: 'ep_1',
              sequence_no: 1,
              source_paragraph_id: 'para_2',
              title: '推进全景',
              ten_elements_json: {
                shot_size: '中景',
                camera_angle: '平视',
                camera_movement: '缓慢推进',
                subject_action: '穿过气闸门进入实验室',
                dialogue: '欢迎来到空间站。',
                lighting: '冷白漫射光',
                atmosphere: '未来科研感',
                sound_fx: '机械门开启声',
                duration_sec: 4,
                aspect_ratio: '16:9',
              },
              pinned_assets_json: [
                { asset_id: 'asset_char_1', asset_kind: 'character', pinned_version: 2, voice_id: 'voice_corp_narrator' },
              ],
              candidates_json: [],
              selected_candidate_id: '',
              status: 'draft',
              created_at: '',
              updated_at: '',
            },
          ],
        })
      }
      if (url.endsWith('/api/v1/drama/episodes/ep_1/shots') && method === 'PUT') {
        const body = JSON.parse(String(init?.body ?? '{}'))
        return Response.json({
          id: body.id || 'shot_new',
          episode_id: 'ep_1',
          sequence_no: body.sequence_no ?? 1,
          source_paragraph_id: body.source_paragraph_id ?? '',
          title: body.title ?? '',
          ten_elements_json: body.ten_elements_json,
          pinned_assets_json: body.pinned_assets_json ?? [],
          candidates_json: body.candidates_json ?? [],
          selected_candidate_id: body.selected_candidate_id ?? '',
          status: body.status ?? 'draft',
          created_at: '',
          updated_at: '',
        })
      }
      if (url.endsWith('/api/v1/drama/episodes/ep_1/shots/shot_1/generate') && method === 'POST') {
        const body = JSON.parse(String(init?.body ?? '{}')) as { kind?: string }
        return Response.json(
          {
            task_id: `task_${body.kind ?? 'video'}`,
            shot: {
              id: 'shot_1',
              episode_id: 'ep_1',
              sequence_no: 1,
              source_paragraph_id: 'para_2',
              title: '推进全景',
              ten_elements_json: {
                shot_size: '中景',
                camera_angle: '平视',
                camera_movement: '缓慢推进',
                subject_action: '穿过气闸门进入实验室',
                dialogue: '欢迎来到空间站。',
                lighting: '冷白漫射光',
                atmosphere: '未来科研感',
                sound_fx: '机械门开启声',
                duration_sec: 4,
                aspect_ratio: '16:9',
              },
              pinned_assets_json: [],
              candidates_json: [
                { id: 'cand_1', kind: body.kind ?? 'video', slot_code: 'drama.shot_image', task_id: 'task_cand', status: 'queued' },
              ],
              selected_candidate_id: '',
              status: 'draft',
              created_at: '',
              updated_at: '',
            },
          },
          { status: 201 },
        )
      }
      if (url.endsWith('/api/v1/drama/episodes/ep_1/continuity') && method === 'GET') {
        return Response.json({ conflicts: [] })
      }
      if (url.endsWith('/api/v1/drama/episodes/ep_1/push-editor') && method === 'POST') {
        return Response.json({ editor_project_id: 'ed_proj_88', clips_count: 1 }, { status: 201 })
      }
      if (url.endsWith('/api/v1/drama/series/ser_1/generate-script') && method === 'POST') {
        return Response.json(
          {
            episode: {
              id: 'ep_llm',
              series_id: 'ser_1',
              episode_number: 2,
              title: '第2集 · AI 警报危机',
              script_text: '林岚：反应堆冷却异常，立刻切换备用链路！',
              paragraphs_json: [
                { id: 'para_llm_1', index: 1, speaker: '林岚', text: '反应堆冷却异常，立刻切换备用链路！' },
              ],
              created_at: '',
              updated_at: '',
            },
            assets: [],
            shots: [
              {
                id: 'shot_llm_1',
                episode_id: 'ep_llm',
                sequence_no: 1,
                source_paragraph_id: 'para_llm_1',
                title: 'AI 生成主控室警报镜头',
                ten_elements_json: {
                  shot_size: '特写',
                  camera_angle: '平视',
                  camera_movement: '缓慢推进',
                  subject_action: '林岚注视红色告警控制台',
                  dialogue: '反应堆冷却异常，立刻切换备用链路！',
                  lighting: '红蓝警示交替光',
                  atmosphere: '紧张科幻',
                  sound_fx: '警报蜂鸣声',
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
            engine_source: 'gpt-4o',
          },
          { status: 201 },
        )
      }
      return Response.json({})
    })

    globalThis.fetch = fetchMock as typeof fetch
    renderDramaPage()

    await waitFor(() => expect(screen.getByText('#1 推进全景')).toBeTruthy())

    // Clicking center shot card highlights its linked paragraph para_2 on the left
    fireEvent.click(screen.getByText('#1 推进全景'))
    expect(screen.getAllByText('para_2')[0].closest('button')?.getAttribute('data-active')).toBe('true')

    // Save world setting & style guide (PATCH series)
    fireEvent.change(screen.getByLabelText('世界观设定'), { target: { value: '近未来轨道路线图' } })
    fireEvent.change(screen.getByLabelText('视觉风格指南'), { target: { value: '高对比冷金属光影' } })
    fireEvent.click(screen.getByRole('button', { name: '保存世界观与风格' }))
    await waitFor(() => expect(screen.getByText(/已保存世界观与风格指南/)).toBeTruthy())

    // Edit 10-element shot and save once busy clears
    fireEvent.click(screen.getByRole('button', { name: '编辑' }))
    fireEvent.change(screen.getByLabelText('景别'), { target: { value: '全景' } })
    fireEvent.change(screen.getByLabelText('光影风格'), { target: { value: '逆光轮廓光' } })
    const saveShotBtn = await waitFor(() => screen.getByRole('button', { name: /保存分镜修改/ }))
    fireEvent.click(saveShotBtn)
    await waitFor(() => expect(screen.getByText(/全景 · 平视 · 缓慢推进 · 逆光轮廓光/)).toBeTruthy())

    // Generate image & video shot candidates separately
    fireEvent.click(screen.getByRole('button', { name: /批量生成分镜图/ }))
    await waitFor(() => expect(screen.getByText(/1 组候选生成/)).toBeTruthy())
    fireEvent.click(screen.getByRole('button', { name: '生成镜头视频' }))
    await waitFor(() =>
      expect(fetchMock).toHaveBeenCalledWith(
        expect.stringContaining('/shots/shot_1/generate'),
        expect.objectContaining({
          method: 'POST',
          body: expect.stringContaining('"kind":"video"'),
        }),
      ),
    )

    // Run continuity check
    fireEvent.click(screen.getByRole('button', { name: '连续性冲突检查' }))
    await waitFor(() => expect(screen.getByText(/连续性检查通过/)).toBeTruthy())

    fireEvent.click(screen.getByRole('button', { name: /一键推送至剪辑台/ }))
    expect(await screen.findByText('/studio/editor?project=ed_proj_88')).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: '返回漫剧工坊' }))
    await screen.findByText('#1 推进全景')

    // LLM one-click scene -> script + storyboard generation
    fireEvent.change(screen.getByLabelText('输入简单场景创意'), {
      target: { value: '空间站深夜能源异常警报' },
    })
    const llmBtn = await waitFor(() => screen.getByRole('button', { name: 'LLM 一键生成剧本与全套分镜' }))
    fireEvent.click(llmBtn)
    await waitFor(() => expect(screen.getByText('#1 AI 生成主控室警报镜头')).toBeTruthy())
    expect(screen.getByText(/AI 漫剧生成完成/)).toBeTruthy()
  }, 15000)

  it('creates videos for the linked episode, fills setting drafts and updates the original project', async () => {
    const episodeId = 'ep_source'
    const shot = {
      id: 'shot_a',
      episode_id: episodeId,
      sequence_no: 1,
      title: '灯塔亮起',
      ten_elements_json: { subject_action: '灯塔亮起', dialogue: '', duration_sec: 4, aspect_ratio: '16:9' },
      pinned_assets_json: [],
      candidates_json: [],
      selected_candidate_id: '',
    }
    const episode = (id: string) => ({ id, series_id: 'ser_1', title: id, script_text: '灯塔亮起。', paragraphs_json: [] })
    const series = { id: 'ser_1', workspace_id: 'ws_demo', title: '海岛冒险记' }
    const draft = { kind: 'scene', name: '废弃灯塔', description: '石砌外墙与蓝色顶灯' }
    const calls: string[] = []
    globalThis.fetch = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const path = new URL(String(input)).pathname
      const body = JSON.parse(String(init?.body ?? '{}'))
      switch (path) {
        case '/api/v1/drama/series':
          return Response.json({ items: [{ ...series, id: 'ser_other' }, series] })
        case '/api/v1/drama/series/ser_1':
          return Response.json({ series, assets: [], episodes: [episode('ep_other'), episode(episodeId)] })
        case '/api/v1/drama/series/ser_1/bible-draft':
          expect(body.episode_id).toBe(episodeId)
          return Response.json({ world_setting: 'AI 世界观', style_guide: '冷色电影光', assets: [draft] })
        case '/api/v1/drama/series/ser_1/assets':
          expect(body).toMatchObject({ name: draft.name, description: '保留原有灯塔色彩' })
          return Response.json({ ...body, id: 'asset_a', locked_version: 1 })
        case '/api/v1/drama/episodes/ep_source/shots':
          return Response.json({ items: [] })
        case '/api/v1/drama/episodes/ep_source/generate-storyboard':
          calls.push('storyboard')
          return Response.json({ shots: [shot] })
        case '/api/v1/drama/episodes/ep_source/continuity':
          calls.push('continuity')
          return Response.json({ conflicts: [] })
        case '/api/v1/drama/episodes/ep_source/shots/shot_a/generate':
          expect(body.kind).toBe('video')
          calls.push('video')
          return Response.json({ shot: { ...shot, candidates_json: [
            { id: 'video_a', kind: 'video', status: 'succeeded', media_url: '/api/v1/media/example.mp4' },
          ] } })
        case '/api/v1/drama/episodes/ep_source/push-editor':
          expect(body.editor_project_id).toBe('ed_older')
          return Response.json({ editor_project_id: 'ed_older' })
        default:
          return Response.json({ items: [] })
      }
    }) as typeof fetch
    renderDramaPage('/studio/drama?series=ser_1&episode=ep_source&editor=ed_older')

    const world = await screen.findByLabelText('世界观设定')
    fireEvent.change(world, { target: { value: '已编辑的世界观' } })
    fireEvent.click(screen.getByRole('button', { name: 'AI 补全设定' }))
    await screen.findByText('AI 生成的设定草稿')
    expect((world as HTMLTextAreaElement).value).toBe('已编辑的世界观')
    expect((screen.getByLabelText('视觉风格指南') as HTMLTextAreaElement).value).toBe('冷色电影光')
    fireEvent.change(screen.getByLabelText('设定草稿描述 · 废弃灯塔'), { target: { value: '保留原有灯塔色彩' } })
    fireEvent.click(screen.getByRole('button', { name: '加入固定设定库' }))
    await screen.findByText('已将 AI 草稿加入固定设定库')

    fireEvent.click(screen.getByRole('button', { name: '剧本生成分镜视频' }))
    await screen.findByText('分镜视频就绪 1/1')
    expect(calls).toEqual(['storyboard', 'continuity', 'video'])
    fireEvent.click(screen.getByRole('button', { name: '更新原剪辑工程' }))
    expect(await screen.findByText('/studio/editor?project=ed_older')).toBeTruthy()
  }, 15000)

  it('re-enables batch and single-shot video generation after task centre cancellation', async () => {
    const series = { id: 'ser_retry', workspace_id: 'ws_demo', title: '海岛冒险记' }
    const episode = { id: 'ep_retry', series_id: series.id, title: '灯塔', script_text: '灯塔亮起。', paragraphs_json: [] }
    const candidate = { id: 'cand_video', task_id: 'tsk_video', slot_code: 'drama.shot_video', kind: 'video', status: 'running', media_url: '' }
    const shot = {
      id: 'shot_retry', episode_id: episode.id, sequence_no: 1, title: '灯塔亮起',
      ten_elements_json: { subject_action: '灯塔亮起', duration_sec: 4, aspect_ratio: '16:9' },
      pinned_assets_json: [], candidates_json: [candidate],
    }
    let submissions = 0
    globalThis.fetch = vi.fn(async (input: RequestInfo | URL) => {
      switch (new URL(String(input)).pathname) {
        case '/api/v1/drama/series':
          return Response.json({ items: [series] })
        case '/api/v1/drama/series/ser_retry':
          return Response.json({ series, assets: [], episodes: [episode] })
        case '/api/v1/drama/episodes/ep_retry/shots':
          return Response.json({ items: [shot] })
        case '/api/v1/tasks/tsk_video/cancel':
          candidate.status = 'cancelled'
          return Response.json({ id: candidate.task_id, status: candidate.status })
        case '/api/v1/drama/episodes/ep_retry/continuity':
          return Response.json({ conflicts: [] })
        case '/api/v1/drama/episodes/ep_retry/shots/shot_retry/generate':
          submissions++
          return Response.json({ shot: { ...shot, candidates_json: [...shot.candidates_json,
            { ...candidate, id: 'cand_retry', task_id: 'tsk_retry', status: 'queued' }] } })
        default:
          return Response.json({ items: [] })
      }
    }) as typeof fetch
    renderDramaPage()

    const batch = screen.getByRole<HTMLButtonElement>('button', { name: '剧本生成分镜视频' })
    const single = await screen.findByRole<HTMLButtonElement>('button', { name: '生成镜头视频' })
    expect(batch.disabled).toBe(true)
    expect(single.disabled).toBe(true)

    await cancelTask(candidate.task_id)
    await screen.findByText('已取消')
    expect(batch.disabled).toBe(false)
    expect(single.disabled).toBe(false)

    fireEvent.click(batch)
    await screen.findByTestId('drama-candidate-cand_retry')
    expect(submissions).toBe(1)
    expect(batch.disabled).toBe(true)
  })

  it('shows one-click repair controls for continuity conflicts and avoids jargon', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input)
      const method = (init?.method ?? 'GET').toUpperCase()
      if (url.endsWith('/api/v1/drama/series?workspace_id=ws_demo') && method === 'GET') {
        return Response.json({
          items: [
            {
              id: 'ser_1',
              workspace_id: 'ws_demo',
              owner_user_id: 'u1',
              dept_id: 'd1',
              title: '量子黎明',
              world_setting: '',
              style_guide: '',
              created_at: '',
              updated_at: '',
            },
          ],
        })
      }
      if (url.endsWith('/api/v1/drama/series/ser_1') && method === 'GET') {
        return Response.json({
          series: { id: 'ser_1', workspace_id: 'ws_demo', title: '量子黎明' },
          assets: [
            {
              id: 'asset_char_1',
              series_id: 'ser_1',
              kind: 'character',
              name: '林岚',
              description: '科研服',
              locked_version: 2,
              ref_image_urls: [],
              voice_id: 'voice_corp_narrator',
              style_tokens: [],
              created_at: '',
              updated_at: '',
            },
          ],
          episodes: [
            {
              id: 'ep_1',
              series_id: 'ser_1',
              episode_number: 1,
              title: '第1集',
              script_text: '林岚：你好。',
              paragraphs_json: [{ id: 'para_1', index: 1, speaker: '林岚', text: '你好。' }],
              created_at: '',
              updated_at: '',
            },
          ],
        })
      }
      if (url.endsWith('/api/v1/drama/episodes/ep_1/shots') && method === 'GET') {
        return Response.json({
          items: [
            {
              id: 'shot_1',
              episode_id: 'ep_1',
              sequence_no: 1,
              source_paragraph_id: 'para_1',
              title: '推进镜头',
              ten_elements_json: {
                shot_size: '中景',
                camera_angle: '平视',
                camera_movement: '缓慢推进',
                subject_action: '林岚走进房间',
                dialogue: '你好。',
                lighting: '冷白光',
                atmosphere: '科幻',
                sound_fx: '环境音',
                duration_sec: 4,
                aspect_ratio: '16:9',
              },
              pinned_assets_json: [
                { asset_id: 'asset_char_1', asset_kind: 'character', pinned_version: 1 },
              ],
              candidates_json: [],
              selected_candidate_id: '',
              status: 'draft',
              created_at: '',
              updated_at: '',
            },
          ],
        })
      }
      if (url.endsWith('/api/v1/drama/episodes/ep_1/continuity') && method === 'GET') {
        return Response.json({
          conflicts: [
            {
              shot_id: 'shot_1',
              shot_title: '推进镜头',
              asset_id: 'asset_char_1',
              code: 'stale_asset_version',
              message: '资产「林岚」已更新至 v2，当前分镜仍锁定 v1',
            },
          ],
        })
      }
      if (url.endsWith('/api/v1/drama/episodes/ep_1/continuity/repair') && method === 'POST') {
        return Response.json({
          fixed_count: 1,
          shots: [
            {
              id: 'shot_1',
              episode_id: 'ep_1',
              sequence_no: 1,
              source_paragraph_id: 'para_1',
              title: '推进镜头',
              ten_elements_json: {
                shot_size: '中景',
                camera_angle: '平视',
                camera_movement: '缓慢推进',
                subject_action: '林岚走进房间',
                dialogue: '你好。',
                lighting: '冷白光',
                atmosphere: '科幻',
                sound_fx: '环境音',
                duration_sec: 4,
                aspect_ratio: '16:9',
              },
              pinned_assets_json: [
                {
                  asset_id: 'asset_char_1',
                  asset_kind: 'character',
                  pinned_version: 2,
                  voice_id: 'voice_corp_narrator',
                },
              ],
              candidates_json: [],
              selected_candidate_id: '',
              status: 'draft',
              created_at: '',
              updated_at: '',
            },
          ],
          remaining_conflicts: [],
        })
      }
      return Response.json({})
    })

    globalThis.fetch = fetchMock as typeof fetch
    const { container } = renderDramaPage()

    await waitFor(() => expect(screen.getByText('#1 推进镜头')).toBeTruthy())
    expect(container.textContent).not.toContain('圣经')
    expect(screen.getByText('角色与场景固定设定库')).toBeTruthy()
    expect(screen.getByRole('button', { name: '锁定并保存设定' })).toBeTruthy()

    fireEvent.click(screen.getByRole('button', { name: '连续性冲突检查' }))
    await waitFor(() => expect(screen.getByTestId('drama-conflicts-panel')).toBeTruthy())
    expect(screen.getByTestId('drama-repair-conflict-0')).toBeTruthy()

    fireEvent.click(screen.getByTestId('drama-repair-all-conflicts'))
    await waitFor(() => expect(screen.getByText(/已自动修复连续性冲突: 1/)).toBeTruthy())
    expect(screen.getByText(/连续性检查通过：所有固定设定版本与音色绑定一致/)).toBeTruthy()
    expect(screen.getByText('asset_char_1 @ v2')).toBeTruthy()
  })

  it('supports candidate preview/selection, entity deletion, 240s run status recovery, and empty workspace reset', async () => {
    let seriesDeleted = false
    let ws2Pending = false
    const shotData = {
      id: 'shot_1',
      episode_id: 'ep_1',
      sequence_no: 1,
      source_paragraph_id: 'para_1',
      title: '可预览分镜',
      ten_elements_json: {
        shot_size: '中景',
        camera_angle: '平视',
        camera_movement: '缓慢推进',
        subject_action: '主角转身',
        dialogue: '准备起航。',
        lighting: '柔光',
        atmosphere: '科幻',
        sound_fx: '风声',
        duration_sec: 4,
        aspect_ratio: '16:9',
      },
      pinned_assets_json: [],
      candidates_json: [
        {
          id: 'cand_ready',
          task_id: 'tsk_ready',
          slot_code: 'drama.shot_image',
          kind: 'image',
          status: 'succeeded',
          media_url: '/api/v1/media/outputs/ws_demo/cand_ready.png',
          selected: false,
        },
        {
          id: 'cand_fail',
          task_id: 'tsk_fail',
          slot_code: 'drama.shot_video',
          kind: 'video',
          status: 'failed',
          error_message: '视频适配器未就绪',
          media_url: '',
          selected: false,
        },
      ],
      selected_candidate_id: '',
      status: 'ready',
      created_at: '',
      updated_at: '',
    }

    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input)
      const method = (init?.method ?? 'GET').toUpperCase()
      if (url.endsWith('/api/v1/drama/series?workspace_id=ws_demo') && method === 'GET') {
        return Response.json({
          items: seriesDeleted
            ? []
            : [{ id: 'ser_1', workspace_id: 'ws_demo', owner_user_id: 'u1', dept_id: 'd1', title: '空间站剧集', world_setting: '', style_guide: '', created_at: '', updated_at: '' }],
        })
      }
      if (url.endsWith('/api/v1/drama/series?workspace_id=ws_empty') && method === 'GET') {
        ws2Pending = false
        return Response.json({ items: [] })
      }
      if (url.endsWith('/api/v1/drama/series/ser_1') && method === 'GET') {
        return Response.json({
          series: { id: 'ser_1', workspace_id: 'ws_demo', title: '空间站剧集' },
          assets: [],
          episodes: [{ id: 'ep_1', series_id: 'ser_1', episode_number: 1, title: '第1集', script_text: '林岚：你好', paragraphs_json: [] }],
        })
      }
      if (url.endsWith('/api/v1/drama/series/ser_1/generation-runs') && method === 'GET') {
        return Response.json({
          items: [
            {
              id: 'dgr_1',
              workspace_id: 'ws_demo',
              series_id: 'ser_1',
              kind: 'script',
              status: 'failed',
              prompt_summary: '星港危机',
              error_message: 'LLM 超时 (240s)',
              created_at: '',
              updated_at: '',
            },
          ],
        })
      }
      if (url.endsWith('/api/v1/drama/episodes/ep_1/shots') && method === 'GET') {
        return Response.json({ items: [shotData] })
      }
      if (url.endsWith('/api/v1/drama/episodes/ep_1/shots/shot_1/select-candidate') && method === 'POST') {
        return Response.json({
          ...shotData,
          selected_candidate_id: 'cand_ready',
          candidates_json: shotData.candidates_json.map((c) => ({
            ...c,
            selected: c.id === 'cand_ready',
          })),
        })
      }
      if (url.endsWith('/api/v1/drama/episodes/ep_1/shots/shot_1') && method === 'DELETE') {
        return Response.json({ deleted: true })
      }
      if (url.endsWith('/api/v1/drama/episodes/ep_1') && method === 'DELETE') {
        return Response.json({ deleted: true })
      }
      if (url.endsWith('/api/v1/drama/series/ser_1') && method === 'DELETE') {
        seriesDeleted = true
        return Response.json({ deleted: true })
      }
      return Response.json({})
    })

    globalThis.fetch = fetchMock as typeof fetch
    function DynamicWsDrama() {
      return (
        <Routes>
          <Route element={<Outlet context={{ activeWorkspace: { id: ws2Pending ? 'ws_empty' : 'ws_demo', name: 'Demo' } }} />}>
            <Route path="/studio/drama" element={<DramaStudioPage />} />
          </Route>
        </Routes>
      )
    }

    const { rerender } = render(
      <StudioTheme>
        <MemoryRouter initialEntries={['/studio/drama']}>
          <DynamicWsDrama />
        </MemoryRouter>
      </StudioTheme>,
    )

    await waitFor(() => expect(screen.getByText('#1 可预览分镜')).toBeTruthy())
    // Real preview img and failure message displayed; 240s persisted failed run displayed
    expect((screen.getByAltText('可预览分镜') as HTMLImageElement).src).toContain('/api/v1/media/outputs/ws_demo/cand_ready.png')
    expect(screen.getByText('视频适配器未就绪')).toBeTruthy()
    expect(screen.getByText('LLM 超时 (240s)')).toBeTruthy()

    // Select candidate
    fireEvent.click(screen.getByRole('button', { name: '选用此候选' }))
    await waitFor(() => expect(screen.getByRole('button', { name: '已选用' })).toBeTruthy())

    // Delete shot
    fireEvent.click(screen.getByRole('button', { name: '删除分镜' }))
    await waitFor(() => expect(screen.queryByText('#1 可预览分镜')).toBeNull())

    // Switch to empty workspace -> immediately clears series and shows empty state
    ws2Pending = true
    rerender(
      <StudioTheme>
        <MemoryRouter initialEntries={['/studio/drama']}>
          <DynamicWsDrama />
        </MemoryRouter>
      </StudioTheme>,
    )
    await waitFor(() => expect(screen.getByText('暂无漫剧系列')).toBeTruthy())
  })
})
