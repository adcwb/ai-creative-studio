-- 0021_ensure_universal_director_skills.sql: Idempotently ensure the 3 vendor-agnostic universal director skills exist on all environments.
INSERT INTO agent_skills (id, slug, name, category, studio_domain, description, visibility_scope, active_version_id, status, created_by)
VALUES
 ('skill_visual_composition', 'visual-composition-architect', '通用视觉构图师', 'image', 'image', '跨模型通用的高采纳率图像美学编译规范，含光影焦段、多图参考锚定与单张精出成本纪律。', 'company', 'skv_visual_composition_100', 'active', 'system'),
 ('skill_drama_continuity', 'drama-continuity-director', '漫剧轴线与连载导演', 'drama', 'drama', '执行影视 180° 轴线规则、静动分镜解耦、角色视觉 DNA 锁定与跨集状态一致性核查。', 'company', 'skv_drama_continuity_100', 'active', 'system'),
 ('skill_motion_choreographer', 'cinematic-motion-choreographer', '电影运镜与音画编导', 'drama', 'drama', '控制 5-10 秒单一物理动作预算、标准运镜词法、首尾帧接力与对白口型/音效协同。', 'company', 'skv_motion_choreographer_100', 'active', 'system')
ON CONFLICT (slug) DO UPDATE SET
    status = 'active',
    active_version_id = COALESCE(agent_skills.active_version_id, EXCLUDED.active_version_id);

INSERT INTO agent_skill_versions (id, skill_id, semver, skill_markdown, input_schema_json, bound_tool_names, published_by)
SELECT v.id, s.id, '1.0.0', v.markdown, '{"type":"object","properties":{}}'::jsonb, v.tools, 'system'
FROM (VALUES
 ('skv_visual_composition_100', 'visual-composition-architect', ARRAY['studio_create_image','studio_canvas_generate'],
  E'---\nname: 通用视觉构图师\nslug: visual-composition-architect\ncategory: image\nstudio_domain: image\ndescription: 跨模型通用的高采纳率视觉构图、光影焦段与单张精出规范。\ntools: [studio_create_image, studio_canvas_generate]\n---\n## 通用高命中提示词结构\n按以下顺序组织单一静态关键帧提示词（兼容百炼、Google Nano Banana/Gemini、OpenAI、Flux 等任意模型）：\n1. **核心主体与表情定格**：明确主体特征、服饰锚点、瞬间姿态与眼神焦点。\n2. **空间站位与构图法则**：注明三分法/中心对称/前景遮挡、主体左/右位置与视线方向。\n3. **光学镜头与景深**：写明景别（特写/中近景/全景）与等效焦段（如 35mm 叙事 / 85mm 浅景深人像）。\n4. **光影方向与色温**：指明主光方向（侧逆光/轮廓光/伦勃朗光）、色温对比与环境介质（雾气/雨丝/反光）。\n5. **材质与纯净画风**：区分写实摄影、2D 国漫/日漫、3D CG 与商业海报，禁止混杂。\n\n## 防废片与成本纪律\n- 严禁在静态生图提示词中写入多阶段连续动作词（如“转身拔剑冲向门口再回头”）。\n- 多图参考时逐一声明图1/图2/图3各自绑定的角色或场景身份，避免混脸串衣。\n- **默认单张精出（count=1）**：未经用户明确要求对比，严禁擅自并发 4 张浪费模型额度。'),
 ('skv_drama_continuity_100', 'drama-continuity-director', ARRAY['read_story_bible','studio_create_drama','studio_drama_batch_generate'],
  E'---\nname: 漫剧轴线与连载导演\nslug: drama-continuity-director\ncategory: drama\nstudio_domain: drama\ndescription: 保障漫剧跨镜头角色一致、180° 轴线正反打正确与跨集状态延续。\ntools: [read_story_bible, studio_create_drama, studio_drama_batch_generate]\n---\n## 导演连贯性铁律\n1. **先读圣经再续写**：续写新分集前必须调用 `read_story_bible`，沿用既有 `series_id`、角色名称、服装描述与上集 `state_summary`，严禁重复建角。\n2. **静动解耦拆镜**：每个分镜必须区分静态关键帧描述 `static_composition`（纯定格画面）与时序动作 `motion_directive`（纯 5-10 秒运镜与单一物理变化）。\n3. **180° 对话轴线规则**：双人正反打镜头必须保持视线方向相反且空间关系一致（A 在左看右，B 在右看左），禁止无交代越轴。\n4. **跨集状态继承**：准确记录换装、伤痕、持有道具及地点变化，确保下一集第 1 镜自然顺接上一集尾帧悬念。'),
 ('skv_motion_choreographer_100', 'cinematic-motion-choreographer', ARRAY['read_story_bible','studio_drama_batch_generate','studio_drama_push_editor'],
  E'---\nname: 电影运镜与音画编导\nslug: cinematic-motion-choreographer\ncategory: drama\nstudio_domain: drama\ndescription: 优化 5-10 秒视频物理运镜、首尾帧接力与对白口型/音效对齐。\ntools: [read_story_bible, studio_drama_batch_generate, studio_drama_push_editor]\n---\n## 视频运镜与节奏规范\n1. **单镜动作预算**：5 秒镜头只允许 1 个主动作 + 1 个运镜矢量；10 秒镜头不超过 2 个顺滑衔接动作，严禁堆砌复杂打斗转折。\n2. **I2V 减法法则**：已有首帧关键帧图时，视频提示词去掉冗长世界观与服饰复述，聚焦“运镜 + 主体微动/动作轨迹 + 风/光影反馈”，减少纹理沸腾与崩脸。\n3. **音画驱动优先级**：有对白的镜头优先先生成 TTS 干声，再提交视频生成以对接支持 `audio_url` 的原生口型模型；纯动作/空镜保留 `sound_fx` 描述以开启同步环境音效。\n4. **首尾帧接力**：需要长镜头连贯时，利用上一镜视频尾帧作为下一镜首帧，避免硬切跳戏。\n5. **成片确认**：推送剪辑台前检查各镜 `video_status` 与 `audio_status`，如实告知缺失项，不静默产出无声定格片。')
) AS v(id, slug, tools, markdown)
JOIN agent_skills s ON s.slug = v.slug
ON CONFLICT DO NOTHING;

UPDATE agent_skills s
SET active_version_id = v.id
FROM agent_skill_versions v
WHERE v.skill_id = s.id
  AND s.slug IN ('visual-composition-architect', 'drama-continuity-director', 'cinematic-motion-choreographer')
  AND (s.active_version_id IS NULL OR NOT EXISTS (SELECT 1 FROM agent_skill_versions existing WHERE existing.id = s.active_version_id));
