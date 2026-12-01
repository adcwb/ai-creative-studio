-- 0010_v2_completion_batch1.sql: Batch 1 permissions, modality constraints, canonical slots, and asset kinds.

-- B1: Register menu:studio:image and grant to creator roles (reviewer excluded).
INSERT INTO iam_role_permissions (role_id, permission_code)
VALUES
    ('role_super_admin', 'menu:studio:image'),
    ('role_dept_manager', 'menu:studio:image'),
    ('role_senior_designer', 'menu:studio:image'),
    ('role_designer', 'menu:studio:image')
ON CONFLICT (role_id, permission_code) DO NOTHING;

-- B2: Expand modality CHECK constraints to include image_cutout.
ALTER TABLE ai_model_capabilities DROP CONSTRAINT IF EXISTS ai_model_capabilities_modality_check;
ALTER TABLE ai_model_capabilities
    ADD CONSTRAINT ai_model_capabilities_modality_check CHECK (modality IN (
        'text_chat', 'image_generation', 'image_inpaint', 'image_cutout', 'video_generation',
        'audio_tts', 'audio_asr', 'avatar_lipsync', 'avatar_rtc'
    ));

ALTER TABLE ai_slot_bindings DROP CONSTRAINT IF EXISTS ai_slot_bindings_modality_check;
ALTER TABLE ai_slot_bindings
    ADD CONSTRAINT ai_slot_bindings_modality_check CHECK (modality IN (
        'text_chat', 'image_generation', 'image_inpaint', 'image_cutout', 'video_generation',
        'audio_tts', 'audio_asr', 'avatar_lipsync', 'avatar_rtc'
    ));

-- B2: Seed new canonical platform semantic slots.
INSERT INTO ai_slot_bindings (slot_code, display_name, modality)
VALUES
    ('image.prompt_enhance', '图像提示词增强', 'text_chat'),
    ('canvas.image_inpaint', '无限画布蒙版局部重绘', 'image_inpaint'),
    ('canvas.image_cutout', '无限画布服务端智能去背景', 'image_cutout'),
    ('drama.shot_image', '漫剧镜头首尾帧生成', 'image_generation')
ON CONFLICT (slot_code) DO NOTHING;

-- B6: Expand enterprise_assets.kind to include image and video.
ALTER TABLE enterprise_assets DROP CONSTRAINT IF EXISTS enterprise_assets_kind_check;
ALTER TABLE enterprise_assets
    ADD CONSTRAINT enterprise_assets_kind_check CHECK (kind IN (
        'character', 'scene', 'prop', 'brand', 'audio', 'image', 'video'
    ));
