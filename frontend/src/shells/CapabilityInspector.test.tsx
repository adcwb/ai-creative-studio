import { render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { AssetDrawer } from '../asset-drawer/AssetDrawer'
import { StudioTheme } from '../design-system/StudioTheme'
import { useShellStore } from '../stores/shell'
import { CapabilityInspector } from './CapabilityInspector'

describe('CapabilityInspector & live AssetDrawer', () => {
  const originalFetch = globalThis.fetch

  beforeEach(() => {
    vi.restoreAllMocks()
    useShellStore.setState({ assetDrawerOpen: true })
  })

  afterEach(() => {
    globalThis.fetch = originalFetch
  })

  it('renders dynamic aspect ratios and maxReferenceImages from /api/v1/catalog/slots and loads /api/v1/assets', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input)
      if (url.endsWith('/api/v1/catalog/slots')) {
        return Response.json({
          items: [
            {
              binding: {
                slot_code: 'canvas.default_image',
                display_name: '默认生图槽位',
                modality: 'image_generation',
                candidate_capability_ids: [],
                updated_at: '',
              },
              provider_code: 'ark',
              model_code: 'seedream-3.0',
              primary: {
                id: 'cap_1',
                model_id: 'm1',
                modality: 'image_generation',
                enabled: true,
                created_at: '',
                updated_at: '',
                capability_spec: {
                  modality: 'image_generation',
                  aspectRatios: ['1:1', '16:9'],
                  resolutions: ['1K', '2K'],
                  maxReferenceImages: 2,
                  supportsInpaintMask: true,
                },
              },
            },
          ],
        })
      }
      if (url.includes('/api/v1/assets')) {
        return Response.json({
          items: [
            {
              id: 'ast_1',
              workspace_id: 'ws_demo',
              owner_user_id: 'u1',
              dept_id: 'd1',
              scope_level: 2,
              scope: 'group',
              kind: 'brand',
              name: '双十一品牌主标',
              media_url: 's3://studio/brand/logo.png',
              locked_version: 1,
              created_at: '',
              updated_at: '',
            },
          ],
        })
      }
      return Response.json({ items: [] })
    })

    globalThis.fetch = fetchMock as typeof fetch
    render(
      <StudioTheme>
        <CapabilityInspector studioDomain="canvas" />
        <AssetDrawer workspaceId="ws_demo" />
      </StudioTheme>,
    )

    await waitFor(() => expect(screen.getByText('16:9')).toBeTruthy())
    expect(screen.queryByText('9:16')).toBeNull()
    expect(screen.getByText('参考图上限: 2')).toBeTruthy()
    expect(screen.getByText('支持蒙版局部重绘')).toBeTruthy()
    await waitFor(() => expect(screen.getByText('双十一品牌主标')).toBeTruthy())
  })

  it('prefers video/editor slot over audio ASR and displays live EditorInspectorContext', async () => {
    useShellStore.setState({
      editorContext: {
        projectId: 'ed_demo',
        title: '锚潮群岛成片',
        width: 1920,
        height: 1080,
        fps: 25,
        totalMs: 12000,
        playheadMs: 3000,
        trackCount: 4,
        clipCount: 6,
        renderableVideoClips: 3,
        legacyMediaClips: 0,
        duckingEnabled: true,
        ducked: true,
        bgmGain: 0.25,
        selectedClip: {
          trackName: '主视频轨',
          trackKind: 'video',
          label: '航拍灯塔',
          startMs: 0,
          durationMs: 4000,
          volume: 1,
          hasMedia: true,
        },
      },
    })

    globalThis.fetch = vi.fn(async () =>
      Response.json({
        items: [
          {
            binding: {
              slot_code: 'audio.asr',
              display_name: '声音实验室转录',
              modality: 'audio_asr',
              candidate_capability_ids: [],
              updated_at: '',
            },
            provider_code: 'bailian',
            model_code: 'qwen-audio-asr',
            primary: {
              id: 'cap_asr',
              model_id: 'm_asr',
              modality: 'audio_asr',
              enabled: true,
              created_at: '',
              updated_at: '',
              capability_spec: { modality: 'audio_asr', maxPromptChars: 4000 },
            },
          },
          {
            binding: {
              slot_code: 'video.default',
              display_name: '默认视频合成槽位',
              modality: 'video_generation',
              candidate_capability_ids: ['cap_cand_1'],
              fallback_capability_id: 'cap_fb_1',
              updated_at: '',
            },
            provider_code: 'ark',
            model_code: 'seedance-1.0',
            primary: {
              id: 'cap_vid',
              model_id: 'm_vid',
              modality: 'video_generation',
              enabled: true,
              created_at: '',
              updated_at: '',
              capability_spec: {
                modality: 'video_generation',
                aspectRatios: ['16:9', '9:16'],
                durations: [5, 10],
              },
            },
          },
        ],
      }),
    ) as typeof fetch

    render(
      <StudioTheme>
        <CapabilityInspector studioDomain="editor" />
      </StudioTheme>,
    )

    await waitFor(() => expect(screen.getByTestId('inspector-editor-context')).toBeTruthy())
    expect(screen.getByText('锚潮群岛成片')).toBeTruthy()
    expect(screen.getByText('可渲染导出')).toBeTruthy()
    expect(screen.getByText('航拍灯塔')).toBeTruthy()
    await waitFor(() => expect(screen.getByText('seedance-1.0')).toBeTruthy())
    expect(screen.getByText('已配容灾回退')).toBeTruthy()
    expect(screen.getByText('10s')).toBeTruthy()
    expect(screen.getByTestId('copy-capability-spec-btn')).toBeTruthy()
  })
})
