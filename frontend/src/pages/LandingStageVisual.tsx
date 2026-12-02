import { useI18n } from '../i18n'

export type StageKey = 'canvas' | 'drama' | 'image' | 'audio' | 'avatar'

const AUDIO_SPECTRUM_HEIGHTS = [
  24, 42, 68, 52, 86, 60, 94, 72, 48, 88, 64, 96, 58, 76, 44, 82, 66, 90, 54, 70, 38, 62, 46, 30,
]

const PHONEME_BAR_HEIGHTS = [38, 74, 92, 64, 86, 48, 78, 56]

const IMAGE_HISTOGRAM_HEIGHTS = [18, 28, 44, 62, 78, 92, 84, 68, 54, 72, 86, 64, 48, 36, 24]

export function LandingStageVisual({
  stageKey,
  img,
  alt,
}: {
  stageKey: StageKey
  img?: string
  alt: string
}) {
  const { t } = useI18n()

  if (stageKey === 'canvas' && img) {
    return <img key="canvas" src={img} alt={alt} className="landing-stage-img" />
  }

  if (stageKey === 'drama') {
    return (
      <div className="stage-scene stage-scene-drama" data-testid="landing-stage-drama" aria-label={alt}>
        <div className="stage-scene-glow is-drama" aria-hidden="true" />
        <div className="stage-scene-topbar">
          <div className="stage-scene-chip-row">
            <span className="stage-chip is-accent">EP.01</span>
            <span className="stage-chip">STORY BIBLE LOCKED</span>
            <span className="stage-chip">@storyboard-10</span>
          </div>
          <span className="stage-scene-meta">24fps · 16:9</span>
        </div>

        <div className="stage-drama-board">
          <article className="stage-shot-card">
            <div className="stage-shot-head">
              <span className="stage-shot-id">SHOT 01</span>
              <span className="stage-shot-dur">4.0s</span>
            </div>
            <div className="stage-shot-art">
              <svg viewBox="0 0 240 120" className="stage-svg" aria-hidden="true">
                <defs>
                  <linearGradient id="dramaSky1" x1="0" y1="0" x2="1" y2="1">
                    <stop offset="0%" stopColor="#122720" />
                    <stop offset="55%" stopColor="#0f1716" />
                    <stop offset="100%" stopColor="#090c0c" />
                  </linearGradient>
                  <radialGradient id="dramaSun1" cx="0.72" cy="0.34" r="0.38">
                    <stop offset="0%" stopColor="#d9e4b5" stopOpacity="0.92" />
                    <stop offset="45%" stopColor="#3ba880" stopOpacity="0.28" />
                    <stop offset="100%" stopColor="#090c0c" stopOpacity="0" />
                  </radialGradient>
                </defs>
                <rect width="240" height="120" fill="url(#dramaSky1)" />
                <rect width="240" height="120" fill="url(#dramaSun1)" />
                <path d="M0 86 Q60 66 122 80 T240 74 L240 120 L0 120 Z" fill="#13221d" />
                <path d="M0 98 Q85 82 172 95 T240 90 L240 120 L0 120 Z" fill="#0b1110" />
                <rect x="112" y="54" width="16" height="32" rx="1" fill="#d9e4b5" opacity="0.88" />
                <polygon points="112,86 128,86 156,120 84,120" fill="#d9e4b5" opacity="0.14" />
                <path d="M12 18 H26 M12 18 V32 M228 18 H214 M228 18 V32 M12 102 H26 M12 102 V88 M228 102 H214 M228 102 V88" stroke="#d9e4b5" strokeOpacity="0.45" strokeWidth="1.2" fill="none" />
              </svg>
            </div>
            <div className="stage-shot-foot">
              <span>{t('全景 · 推镜')}</span>
              <span className="stage-dot is-emerald" />
            </div>
          </article>

          <article className="stage-shot-card is-active">
            <div className="stage-shot-head">
              <span className="stage-shot-id">SHOT 02</span>
              <span className="stage-shot-dur">3.5s</span>
            </div>
            <div className="stage-shot-art">
              <svg viewBox="0 0 240 120" className="stage-svg" aria-hidden="true">
                <defs>
                  <linearGradient id="dramaBg2" x1="0" y1="0" x2="0" y2="1">
                    <stop offset="0%" stopColor="#162e26" />
                    <stop offset="100%" stopColor="#090b0c" />
                  </linearGradient>
                </defs>
                <rect width="240" height="120" fill="url(#dramaBg2)" />
                <circle cx="120" cy="48" r="22" fill="#0f1514" stroke="#52d1a0" strokeWidth="1.4" />
                <path d="M84 114 C86 84 154 84 156 114" fill="#111a17" stroke="#d9e4b5" strokeOpacity="0.65" strokeWidth="1.4" />
                <path d="M36 92 C86 38 154 38 204 86" fill="none" stroke="#d9e4b5" strokeOpacity="0.48" strokeWidth="1.3" strokeDasharray="4 4" />
                <polygon points="204,86 196,80 199,90" fill="#d9e4b5" opacity="0.7" />
                <line x1="120" y1="8" x2="120" y2="112" stroke="#52d1a0" strokeOpacity="0.22" strokeWidth="1" />
                <line x1="20" y1="60" x2="220" y2="60" stroke="#52d1a0" strokeOpacity="0.18" strokeWidth="1" />
              </svg>
            </div>
            <div className="stage-shot-foot">
              <span>{t('中景 · 移镜')}</span>
              <span className="stage-dot is-emerald" />
            </div>
          </article>

          <article className="stage-shot-card">
            <div className="stage-shot-head">
              <span className="stage-shot-id">SHOT 03</span>
              <span className="stage-shot-dur">2.5s</span>
            </div>
            <div className="stage-shot-art">
              <svg viewBox="0 0 240 120" className="stage-svg" aria-hidden="true">
                <rect width="240" height="120" fill="#0b0f0e" />
                <ellipse cx="124" cy="60" rx="56" ry="38" fill="#18382c" opacity="0.55" />
                <rect x="64" y="24" width="112" height="72" rx="4" fill="none" stroke="#d9e4b5" strokeOpacity="0.4" strokeWidth="1.2" />
                <circle cx="120" cy="60" r="18" fill="none" stroke="#52d1a0" strokeWidth="1.6" />
                <circle cx="120" cy="60" r="6" fill="#d9e4b5" opacity="0.85" />
                <path d="M18 98 L94 74 L148 82 L222 46" fill="none" stroke="#52d1a0" strokeOpacity="0.6" strokeWidth="1.5" />
              </svg>
            </div>
            <div className="stage-shot-foot">
              <span>{t('特写 · 摇镜')}</span>
              <span className="stage-dot is-emerald" />
            </div>
          </article>
        </div>

        <div className="stage-timeline-dock">
          <div className="stage-timeline-head">
            <span>{t('多轨时间线同步')}</span>
            <span className="stage-mono-dim">00:12:08</span>
          </div>
          <div className="stage-timeline-tracks">
            <div className="stage-playhead" aria-hidden="true" />
            <div className="stage-track-row">
              <span className="stage-track-label">V1</span>
              <div className="stage-track-lane">
                <span className="stage-clip is-video" style={{ width: '34%' }} />
                <span className="stage-clip is-video is-selected" style={{ width: '32%' }} />
                <span className="stage-clip is-video" style={{ width: '26%' }} />
              </div>
            </div>
            <div className="stage-track-row">
              <span className="stage-track-label">A1</span>
              <div className="stage-track-lane">
                <span className="stage-clip is-audio" style={{ width: '42%', marginLeft: '6%' }} />
                <span className="stage-clip is-audio" style={{ width: '38%' }} />
              </div>
            </div>
            <div className="stage-track-row">
              <span className="stage-track-label">S1</span>
              <div className="stage-track-lane">
                <span className="stage-clip is-sub" style={{ width: '24%', marginLeft: '8%' }} />
                <span className="stage-clip is-sub" style={{ width: '28%', marginLeft: '4%' }} />
                <span className="stage-clip is-sub" style={{ width: '22%', marginLeft: '4%' }} />
              </div>
            </div>
          </div>
        </div>
      </div>
    )
  }

  if (stageKey === 'image') {
    return (
      <div className="stage-scene stage-scene-image" data-testid="landing-stage-image" aria-label={alt}>
        <div className="stage-scene-glow is-image" aria-hidden="true" />
        <div className="stage-scene-topbar">
          <div className="stage-scene-chip-row">
            <span className="stage-chip is-accent">D65 · 6500K</span>
            <span className="stage-chip">qwen-image-3.0-pro</span>
            <span className="stage-chip">2K RAW</span>
          </div>
          <span className="stage-scene-meta">REF 2/4</span>
        </div>

        <div className="stage-image-table">
          <div className="stage-image-primary">
            <div className="stage-image-badge-row">
              <span className="stage-chip">16:9</span>
              <span className="stage-chip is-accent">{t('主视觉暗房精修')}</span>
            </div>
            <svg viewBox="0 0 360 190" className="stage-svg" aria-hidden="true">
              <defs>
                <linearGradient id="imgStageBg" x1="0" y1="0" x2="1" y2="1">
                  <stop offset="0%" stopColor="#12211c" />
                  <stop offset="60%" stopColor="#0d1112" />
                  <stop offset="100%" stopColor="#080a0b" />
                </linearGradient>
                <linearGradient id="imgBeam" x1="0.15" y1="0" x2="0.85" y2="1">
                  <stop offset="0%" stopColor="#d9e4b5" stopOpacity="0.45" />
                  <stop offset="100%" stopColor="#52d1a0" stopOpacity="0" />
                </linearGradient>
                <linearGradient id="prismMetal" x1="0" y1="0" x2="1" y2="1">
                  <stop offset="0%" stopColor="#d9e4b5" stopOpacity="0.85" />
                  <stop offset="50%" stopColor="#52d1a0" stopOpacity="0.55" />
                  <stop offset="100%" stopColor="#1b3a2e" stopOpacity="0.9" />
                </linearGradient>
              </defs>
              <rect width="360" height="190" fill="url(#imgStageBg)" />
              <polygon points="48,0 138,0 245,190 120,190" fill="url(#imgBeam)" />
              <ellipse cx="184" cy="148" rx="92" ry="18" fill="#060808" stroke="#52d1a0" strokeOpacity="0.32" />
              <polygon points="184,34 242,134 126,134" fill="url(#prismMetal)" stroke="#e8efe0" strokeOpacity="0.55" strokeWidth="1.2" />
              <polygon points="184,34 242,134 184,134" fill="#0a0e0d" opacity="0.38" />
              <circle cx="118" cy="122" r="24" fill="#101816" stroke="#d9e4b5" strokeOpacity="0.6" strokeWidth="1.4" />
              <circle cx="118" cy="122" r="14" fill="none" stroke="#52d1a0" strokeOpacity="0.7" strokeWidth="1" />
              <path d="M16 18 H34 M16 18 V36 M344 18 H326 M344 18 V36 M16 172 H34 M16 172 V154 M344 172 H326 M344 172 V154" stroke="#d9e4b5" strokeOpacity="0.45" strokeWidth="1.2" fill="none" />
            </svg>
            <div className="stage-histogram" aria-hidden="true">
              {IMAGE_HISTOGRAM_HEIGHTS.map((h, idx) => (
                <span key={idx} style={{ height: `${h}%` }} />
              ))}
            </div>
          </div>

          <div className="stage-image-side">
            <div className="stage-ratio-card">
              <div className="stage-ratio-head">
                <span>1:1</span>
                <span className="stage-mono-dim">1536×1536</span>
              </div>
              <div className="stage-ratio-preview is-square">
                <span className="stage-orb" />
              </div>
              <div className="stage-ratio-label">{t('产品主视觉')}</div>
            </div>

            <div className="stage-ratio-card">
              <div className="stage-ratio-head">
                <span>3:4</span>
                <span className="stage-mono-dim">INPAINT READY</span>
              </div>
              <div className="stage-ratio-preview is-poster">
                <span className="stage-grid-rule" />
              </div>
              <div className="stage-ratio-label">{t('海报安全区')}</div>
            </div>
          </div>
        </div>
      </div>
    )
  }

  if (stageKey === 'audio') {
    return (
      <div className="stage-scene stage-scene-audio" data-testid="landing-stage-audio" aria-label={alt}>
        <div className="stage-scene-glow is-audio" aria-hidden="true" />
        <div className="stage-acoustic-flutes" aria-hidden="true" />
        <div className="stage-scene-topbar">
          <div className="stage-scene-chip-row">
            <span className="stage-chip is-accent">48kHz / 24-bit</span>
            <span className="stage-chip">ZERO-SHOT CLONE</span>
            <span className="stage-chip">SNR 62dB</span>
          </div>
          <span className="stage-scene-meta">00:08.42</span>
        </div>

        <div className="stage-audio-pipeline">
          <div className="stage-audio-node">
            <span className="stage-mono-dim">REF</span>
            <strong>{t('样本声纹')}</strong>
            <span className="stage-chip is-accent">98.4%</span>
          </div>
          <span className="stage-audio-arrow" aria-hidden="true">→</span>
          <div className="stage-audio-node is-active">
            <span className="stage-mono-dim">SYNTH</span>
            <strong>{t('角色对白合成')}</strong>
            <span className="stage-chip">48kHz WAV</span>
          </div>
        </div>

        <div className="stage-audio-scope">
          <div className="stage-audio-db">
            <span>0dB</span>
            <span>-12dB</span>
            <span>-24dB</span>
          </div>
          <div className="stage-audio-bars" aria-hidden="true">
            {AUDIO_SPECTRUM_HEIGHTS.map((h, idx) => (
              <span
                key={idx}
                className="stage-audio-bar"
                style={{
                  height: `${h}%`,
                  animationDelay: `${(idx % 6) * 0.16}s`,
                }}
              />
            ))}
          </div>
          <svg viewBox="0 0 600 110" className="stage-wave-svg" preserveAspectRatio="none" aria-hidden="true">
            <path
              d="M0 55 C40 16, 75 94, 115 55 C155 12, 195 96, 240 52 C285 8, 325 98, 370 55 C415 18, 455 90, 500 54 C540 24, 570 82, 600 55"
              fill="none"
              stroke="#52d1a0"
              strokeWidth="2.4"
              strokeOpacity="0.92"
            />
            <path
              d="M0 55 C45 30, 80 80, 125 55 C170 28, 210 84, 255 55 C300 24, 340 86, 385 55 C430 30, 470 78, 515 55 C555 34, 580 70, 600 55"
              fill="none"
              stroke="#d9e4b5"
              strokeWidth="1.6"
              strokeOpacity="0.72"
            />
          </svg>
          <div className="stage-audio-playhead" aria-hidden="true" />
        </div>

        <div className="stage-audio-srt">
          <span className="stage-mono-dim">00:04.20 → 00:08.10</span>
          <span>{t('时间轴字幕已同步导出 · SRT / VTT')}</span>
        </div>
      </div>
    )
  }

  return (
    <div className="stage-scene stage-scene-avatar" data-testid="landing-stage-avatar" aria-label={alt}>
      <div className="stage-scene-glow is-avatar" aria-hidden="true" />
      <div className="stage-scene-topbar">
        <div className="stage-scene-chip-row">
          <span className="stage-chip is-live">● LIVE · WebRTC 18ms</span>
          <span className="stage-chip">ADMIN LOCKED</span>
        </div>
        <span className="stage-scene-meta">1080p60 · OBS CLEAN</span>
      </div>

      <div className="stage-avatar-viewfinder">
        <span className="stage-vf-corner is-tl" aria-hidden="true" />
        <span className="stage-vf-corner is-tr" aria-hidden="true" />
        <span className="stage-vf-corner is-bl" aria-hidden="true" />
        <span className="stage-vf-corner is-br" aria-hidden="true" />
        <span className="stage-vf-safe">ACTION SAFE 90%</span>

        <div className="stage-avatar-telemetry is-left">
          <div className="stage-mono-dim">{t('实时口型驱动')}</div>
          <div className="stage-phoneme-bars" aria-hidden="true">
            {PHONEME_BAR_HEIGHTS.map((h, idx) => (
              <span
                key={idx}
                style={{
                  height: `${h}%`,
                  animationDelay: `${idx * 0.12}s`,
                }}
              />
            ))}
          </div>
          <div className="stage-chip is-accent">SYNC 99.2%</div>
        </div>

        <div className="stage-avatar-presenter">
          <svg viewBox="0 0 240 210" className="stage-svg" aria-hidden="true">
            <defs>
              <radialGradient id="avatarHalo" cx="0.5" cy="0.38" r="0.5">
                <stop offset="0%" stopColor="#52d1a0" stopOpacity="0.32" />
                <stop offset="65%" stopColor="#174435" stopOpacity="0.14" />
                <stop offset="100%" stopColor="#0a0c0d" stopOpacity="0" />
              </radialGradient>
              <linearGradient id="presenterSuit" x1="0" y1="0" x2="1" y2="1">
                <stop offset="0%" stopColor="#202a27" />
                <stop offset="100%" stopColor="#101514" />
              </linearGradient>
            </defs>
            <rect width="240" height="210" fill="transparent" />
            <circle cx="120" cy="86" r="88" fill="url(#avatarHalo)" />
            <ellipse cx="120" cy="96" rx="76" ry="56" fill="none" stroke="#d9e4b5" strokeOpacity="0.24" strokeDasharray="3 5" />
            <circle cx="120" cy="68" r="24" fill="#18221f" stroke="#d9e4b5" strokeOpacity="0.72" strokeWidth="1.4" />
            <path d="M62 198 C65 138 92 118 120 118 C148 118 175 138 178 198 Z" fill="url(#presenterSuit)" stroke="#52d1a0" strokeOpacity="0.65" strokeWidth="1.4" />
            <path d="M104 120 L120 152 L136 120" fill="none" stroke="#d9e4b5" strokeOpacity="0.55" strokeWidth="1.2" />
            <rect x="98" y="64" width="44" height="10" rx="5" fill="none" stroke="#52d1a0" strokeOpacity="0.55" strokeWidth="1" />
          </svg>
        </div>

        <div className="stage-avatar-telemetry is-right">
          <div className="stage-mono-dim">{t('主播无缝接管')}</div>
          <div className="stage-takeover-row">
            <span className="stage-dot is-emerald" />
            <span>READY</span>
          </div>
          <div className="stage-chip">WebRTC FULL DUPLEX</div>
        </div>
      </div>
    </div>
  )
}
