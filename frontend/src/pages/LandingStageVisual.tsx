export type StageKey = 'canvas' | 'drama' | 'image' | 'audio' | 'avatar'

interface StageHudSpec {
  badges: readonly { text: string; accent?: boolean; live?: boolean }[]
  meta: string
}

const STAGE_HUD: Record<StageKey, StageHudSpec> = {
  canvas: {
    badges: [
      { text: 'MULTI-MODEL NODE', accent: true },
      { text: 'INPAINT + CUTOUT' },
    ],
    meta: '2K LAYERED EXPORT',
  },
  drama: {
    badges: [
      { text: 'EP.01 · STORY BIBLE', accent: true },
      { text: '@storyboard-10' },
    ],
    meta: '24fps · 16:9',
  },
  image: {
    badges: [
      { text: 'D65 · 6500K', accent: true },
      { text: '2K RAW CONTRACT' },
    ],
    meta: 'REF 2/4',
  },
  audio: {
    badges: [
      { text: '48kHz / 24-bit', accent: true },
      { text: 'ZERO-SHOT CLONE' },
    ],
    meta: 'SRT / VTT SYNC',
  },
  avatar: {
    badges: [
      { text: 'LIVE · WebRTC 18ms', live: true },
      { text: 'ADMIN LOCKED' },
    ],
    meta: '1080p60 · OBS CLEAN',
  },
}

export function LandingStageVisual({
  stageKey,
  img,
  alt,
}: {
  stageKey: StageKey
  img?: string
  alt: string
}) {
  const hud = STAGE_HUD[stageKey]

  return (
    <div
      className={`landing-stage-visual-frame is-${stageKey}`}
      data-testid={`landing-stage-${stageKey}`}
    >
      {img && (
        <img
          key={stageKey}
          src={img}
          alt={alt}
          className={`landing-stage-img${stageKey === 'drama' ? ' is-drama-graded' : ''}`}
        />
      )}
      <div className="stage-photo-hud" aria-hidden="true">
        <div className="stage-scene-chip-row">
          {hud.badges.map((b) => (
            <span
              key={b.text}
              className={`stage-chip${b.accent ? ' is-accent' : ''}${b.live ? ' is-live' : ''}`}
            >
              {b.text}
            </span>
          ))}
        </div>
        <span className="stage-scene-meta">{hud.meta}</span>
      </div>
    </div>
  )
}
