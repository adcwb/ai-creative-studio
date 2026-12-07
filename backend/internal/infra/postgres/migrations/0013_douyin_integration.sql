-- Built-in Douyin CLI topic-research & transcript extraction skill.
INSERT INTO agent_skills (id, slug, name, category, studio_domain, description, visibility_scope, active_version_id, status, created_by)
VALUES
 ('skill_douyin_assistant', 'douyin-assistant', '抖音选题与账号联动', 'drama', 'drama', '通过内置 douyin-open-cli 读取已授权抖音作品、收藏对标与官方逐字稿，辅助漫剧选题与脚本改写。', 'company', 'skv_douyin_assistant_100', 'active', 'system')
ON CONFLICT DO NOTHING;

INSERT INTO agent_skill_versions (id, skill_id, semver, skill_markdown, input_schema_json, bound_tool_names, published_by)
SELECT v.id, s.id, '1.0.0', v.markdown, '{"type":"object","properties":{"topic":{"type":"string","title":"创作主题或对标方向"}}}'::jsonb, ARRAY['douyin_auth_status','douyin_list_videos','douyin_list_favorites','douyin_extract_video_text'], 'system'
FROM (VALUES
 ('skv_douyin_assistant_100','skill_douyin_assistant',
  E'---\nname: 抖音选题与账号联动\nslug: douyin-assistant\ncategory: drama\nstudio_domain: drama\ndescription: 读取授权抖音账号的作品与收藏文案，提炼分镜节奏与脚本结构。\ntools: [douyin_auth_status, douyin_list_videos, douyin_list_favorites, douyin_extract_video_text]\n---\n先调用 douyin_auth_status 检查当前登录态。若尚未授权，引导用户在顶部「抖音连接」按钮扫码登录。已授权时按需拉取 douyin_list_videos 或 douyin_list_favorites，并对选定作品调用 douyin_extract_video_text 提取官方逐字稿，再拆解开场钩子、情绪转折与十要素分镜建议。')
) AS v(id, skill_id, markdown)
JOIN agent_skills s ON s.id=v.skill_id
ON CONFLICT DO NOTHING;
