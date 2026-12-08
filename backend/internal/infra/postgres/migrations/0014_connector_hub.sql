-- Built-in Feishu & Xiaohongshu Connector Hub assistant skills.
INSERT INTO agent_skills (id, slug, name, category, studio_domain, description, visibility_scope, active_version_id, status, created_by)
VALUES
 ('skill_feishu_assistant', 'feishu-assistant', '飞书文档与知识库联动', 'drama', 'drama', '通过连接器中心调用内置 lark-cli 检索与读取飞书云文档、规划表及项目策划，辅助漫剧剧本创作与设定提取。', 'company', 'skv_feishu_assistant_100', 'active', 'system'),
 ('skill_xiaohongshu_assistant', 'xiaohongshu-assistant', '小红书热点与图文灵感', 'image', 'image', '通过连接器中心调用 xiaohongshu-cli 检索小红书爆款笔记与视觉构图参考，提炼生图提示词或短剧选题。', 'company', 'skv_xiaohongshu_assistant_100', 'active', 'system')
ON CONFLICT DO NOTHING;

INSERT INTO agent_skill_versions (id, skill_id, semver, skill_markdown, input_schema_json, bound_tool_names, published_by)
SELECT v.id, s.id, '1.0.0', v.markdown, '{"type":"object","properties":{"query":{"type":"string","title":"检索主题或文档关键词"}}}'::jsonb, ARRAY['connector_list_available','connector_search_resources','connector_read_resource'], 'system'
FROM (VALUES
 ('skv_feishu_assistant_100','skill_feishu_assistant',
  E'---\nname: 飞书文档与知识库联动\nslug: feishu-assistant\ncategory: drama\nstudio_domain: drama\ndescription: 检索与读取已授权飞书云文档，辅助剧本拆解与设定归纳。\ntools: [connector_list_available, connector_search_resources, connector_read_resource]\n---\n先调用 connector_list_available 确认 feishu 连接器已启用并授权。若未授权，提示用户打开工作台「连接器中心」完成飞书扫码/OAuth 绑定。已授权时调用 connector_search_resources(code="feishu", query=...) 查找文档，并通过 connector_read_resource 提取正文整理成漫剧分镜草案。'),
 ('skv_xiaohongshu_assistant_100','skill_xiaohongshu_assistant',
  E'---\nname: 小红书热点与图文灵感\nslug: xiaohongshu-assistant\ncategory: image\nstudio_domain: image\ndescription: 检索小红书爆款图文笔记并提取视觉构图与文案灵感。\ntools: [connector_list_available, connector_search_resources, connector_read_resource]\n---\n先调用 connector_list_available 检查 xiaohongshu 连接器状态。已就绪时调用 connector_search_resources(code="xiaohongshu", query=...) 搜索相关笔记，再用 connector_read_resource 读取正文与参考配图，帮助用户提炼可执行的高质量生图提示词或视觉分镜参考。')
) AS v(id, skill_id, markdown)
JOIN agent_skills s ON s.id=v.skill_id
ON CONFLICT DO NOTHING;
