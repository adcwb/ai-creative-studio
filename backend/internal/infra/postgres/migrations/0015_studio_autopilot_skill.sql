-- Built-in 全站自动创作导演 (@studio-autopilot) skill.
INSERT INTO agent_skills (id, slug, name, category, studio_domain, description, visibility_scope, active_version_id, status, created_by)
VALUES
 ('skill_studio_autopilot', 'studio-autopilot', '全站自动创作导演', 'general', 'home', '默认全站自动操作技能：根据自然语言自动跳转左侧工作台、填入提示词与参数，并在对话窗口持续汇报创作进度。', 'company', 'skv_studio_autopilot_100', 'active', 'system')
ON CONFLICT DO NOTHING;

INSERT INTO agent_skill_versions (id, skill_id, semver, skill_markdown, input_schema_json, bound_tool_names, published_by)
SELECT v.id, s.id, '1.0.0', v.markdown, '{"type":"object","properties":{}}'::jsonb, ARRAY['studio_navigate','studio_create_image','studio_canvas_generate','studio_create_drama','studio_editor_action','studio_audio_generate'], 'system'
FROM (VALUES
 ('skv_studio_autopilot_100','skill_studio_autopilot',
  E'---\nname: 全站自动创作导演\nslug: studio-autopilot\ncategory: general\nstudio_domain: home\ndescription: 根据用户自然语言指令自动切换工作台、填写提示词与参数并发起创作，同时保持右侧对话窗口实时反馈。\ntools: [studio_navigate, studio_create_image, studio_canvas_generate, studio_create_drama, studio_editor_action, studio_audio_generate]\n---\n当用户要求切换页面或直接创作内容时，请优先调用对应的 studio_* 工具完成页面联动与自动填参执行，不要让用户手动去左侧页面重新输入：\n1. 纯页面跳转（如「打开漫剧工坊」「去声音实验室」）：调用 studio_navigate(route=...)。\n2. 生成图片/海报/概念图：调用 studio_create_image(prompt=优化后的详细视觉提示词, aspect_ratio=..., resolution=...)，前端会自动跳转到「图像创作」页填入并开始生成。\n3. 无限画布多模型并行对比：调用 studio_canvas_generate(prompt=..., aspect_ratio=...)。\n4. 创作漫剧/剧本/分镜短剧：调用 studio_create_drama(scene_idea=..., series_title=..., genre=..., target_shots=...)，自动跳转到「漫剧工坊」建剧拆镜。\n5. 剪辑/播放/渲染 MP4：调用 studio_editor_action(action=open|play|render_mp4|toggle_ducking, project_id=...)。\n6. 创作配音/BGM/音效/打开听写或实时对话：调用 studio_audio_generate(mode=..., prompt=..., style=..., duration_sec=...)。\n工具返回 ui_action 后，简洁告知用户已自动跳转并触发创作，引导其查看左侧页面并支持继续多轮追问。')
) AS v(id, skill_id, markdown)
JOIN agent_skills s ON s.id=v.skill_id
ON CONFLICT DO NOTHING;
