-- Built-in image direction skills for the image workbench.
INSERT INTO agent_skills (id, slug, name, category, studio_domain, description, visibility_scope, active_version_id, status, created_by)
VALUES
 ('skill_image_direction', 'image-art-direction', '图像创作导演', 'image', 'image', '从创意简报整理构图、光影和可执行的生图方案。', 'company', 'skv_image_direction_100', 'active', 'system'),
 ('skill_image_story', 'image-visual-continuity', '系列图像一致性', 'image', 'image', '保持角色、场景和品牌元素一致，规划系列图像。', 'company', 'skv_image_story_100', 'active', 'system')
ON CONFLICT DO NOTHING;

INSERT INTO agent_skill_versions (id, skill_id, semver, skill_markdown, input_schema_json, bound_tool_names, published_by)
SELECT v.id, s.id, '1.0.0', v.markdown, '{"type":"object","properties":{}}'::jsonb, ARRAY['batch_generate_assets'], 'system'
FROM (VALUES
 ('skv_image_direction_100','skill_image_direction',
  E'---\nname: 图像创作导演\nslug: image-art-direction\ncategory: image\nstudio_domain: image\ndescription: 规划构图、光影与生成提示词。\ntools: [batch_generate_assets]\n---\n明确用途、主体、构图、光线和画幅，提供可迭代的图像方案。遇到关键歧义时询问。用户明确要求出图后，将方案转成具体 prompt、aspect_ratio、count，调用 batch_generate_assets 显示确认卡。'),
 ('skv_image_story_100','skill_image_story',
  E'---\nname: 系列图像一致性\nslug: image-visual-continuity\ncategory: image\nstudio_domain: image\ndescription: 设计角色、场景和品牌元素一致的图像系列。\ntools: [batch_generate_assets]\n---\n先根据对话归纳需要锁定的角色外观、场景陈设和品牌色。区分每张图变化的景别或构图，并提出可以复用的提示词。用户明确要求生成后，调用 batch_generate_assets 显示确认卡；只有收到任务编号才报告提交。')
) AS v(id, skill_id, markdown)
JOIN agent_skills s ON s.id=v.skill_id
ON CONFLICT DO NOTHING;
