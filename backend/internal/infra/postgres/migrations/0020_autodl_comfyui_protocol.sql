-- 0020_autodl_comfyui_protocol.sql: Register AutoDL.Art managed ComfyUI workflow protocol and seed MiniMax H3 INT8 video workflow.
ALTER TABLE ai_providers DROP CONSTRAINT IF EXISTS ai_providers_protocol_check;
ALTER TABLE ai_providers ADD CONSTRAINT ai_providers_protocol_check CHECK (protocol IN (
    'openai_chat', 'anthropic_messages', 'gemini_native',
    'ark_visual', 'minimax_video', 'kling_video', 'comfyui_http', 'autodl_comfyui'
));

INSERT INTO ai_providers (
    id, provider_code, display_name, protocol, base_url,
    encrypted_credential, max_concurrency, timeout_ms, status, last_probe_status
) VALUES (
    'prov_autodl_art',
    'autodl_art',
    'AutoDL.Art ComfyUI',
    'autodl_comfyui',
    'https://www.autodl.art',
    '',
    5,
    1800000,
    'active',
    'unknown'
)
ON CONFLICT (provider_code) DO NOTHING;

INSERT INTO ai_models (
    id, provider_id, model_code, display_name, brand_icon, status
)
SELECT
    'mdl_autodl_minimax_h3_int8',
    p.id,
    'minimax_h3_adl_int8',
    'MiniMax H3 多图多音视频 (INT8)',
    'autodl',
    'active'
FROM ai_providers p
WHERE p.provider_code = 'autodl_art'
ON CONFLICT (provider_id, model_code) DO NOTHING;

INSERT INTO ai_model_capabilities (
    id, model_id, modality, capability_spec, enabled
)
SELECT
    'cap_autodl_minimax_h3_int8_video',
    m.id,
    'video_generation',
    '{"modality":"video_generation","aspectRatios":["9:16","16:9"],"resolutions":["768p竖","768p横"],"durations":[1,2,3,4,5,6,7,8,9,10,11,12,13,14,15],"maxReferenceImages":9,"supportsMultiSubjectRef":true,"supportsAudioDrivenVideo":true,"maxPromptChars":15000}'::jsonb,
    TRUE
FROM ai_models m
JOIN ai_providers p ON p.id = m.provider_id
WHERE p.provider_code = 'autodl_art' AND m.model_code = 'minimax_h3_adl_int8'
ON CONFLICT (model_id, modality) DO NOTHING;
