export type StageKey = 'canvas' | 'drama' | 'image' | 'audio' | 'avatar'

interface StageHudSpec {
  captionLeft: string
  captionRight: string
}

const STAGE_HUD: Record<StageKey, StageHudSpec> = {
  canvas: {
    captionLeft: 'MULTI-MODEL NODE · INPAINT + CUTOUT',
    captionRight: '2K LAYERED EXPORT',
  },
  drama: {
    captionLeft: 'EPISODE 01 · STORY BIBLE · @storyboard-10',
    captionRight: '24fps · 16:9',
  },
  image: {
    captionLeft: 'D65 · 6500K · 2K RAW CONTRACT',
    captionRight: 'REF 2/4',
  },
  audio: {
    captionLeft: '48kHz / 24-bit · ZERO-SHOT CLONE',
    captionRight: 'SRT / VTT SYNC',
  },
  avatar: {
    captionLeft: 'WebRTC 18ms · ADMIN LOCKED',
    captionRight: '1080p60 · OBS CLEAN',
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
          className="landing-stage-img"
        />
      )}
      <div className="stage-photo-hud" aria-hidden="true">
        <span className="stage-caption">{hud.captionLeft}</span>
        <span className="stage-caption">{hud.captionRight}</span>
      </div>
    </div>
  )
}
