# 映创 Studio v2 前端（PC 桌面端）

面向企业级私有 AI 创作平台（`1280px ~ 4K` 纯桌面浏览器）的 React 19 + TypeScript + Ant Design 6 前端工程，包含光学零偏色双主题设计系统与中英双语 i18n 基础设施。

## 启动与验证

```sh
npm ci
npm run dev
npm run typecheck
npm run lint
npm run build
npm test
node ../scripts/i18n_check.cjs
```

- `VITE_API_BASE_URL` 指定后端 API 地址；开发服务默认监听 `127.0.0.1:5173`。
- 生产 Nginx（`nginx.conf`）已配置 `/api/` 代理与 SPA 历史路由回退，所有请求经由统一 `/api/v1/*` 契约通信。

## 目录结构

| 目录 | 职责 |
| --- | --- |
| `src/design-system/` | 光学双主题单源（`tokens.ts`、`StudioTheme.tsx`、`themeContext.ts`）与桌面级原子原语（`components/`） |
| `src/i18n/` | 运行时语言上下文、`LanguagePicker`、`englishDictionary.ts` 合并入口与日期/数字本地化 |
| `src/locales/` | 按业务域拆分的英文词典映射（`core.ts`、`appearance.ts`、`shells.ts`、`studios.ts`、`admin.ts`），以中文源字面量为键 |
| `src/style.css` | 桌面全局基线样式、`tabular-nums` 等宽数字工具类与 `:root` 黑曜石暗房防闪烁回退变量 |
| `src/App.tsx` / `src/main.tsx` | 最小洁净编译根组件，挂载 `I18nProvider` 与 `StudioTheme` |

## 设计系统与 i18n 约束

- **桌面端专注**：全站最小视口 `1280px`，不引入 `antd-mobile` 或 `<760px` 窄屏兼容代码。
- **光学双主题单源**：`黑曜石暗房`（`dark`，默认）与 `D65 日光`（`light`）通过 `tokens.ts` 同步输出 CSS 变量（`data-theme` / `data-studio-theme`）与 Ant Design 6 `ConfigProvider` Token；中性画布与表面色 HSL/HSV 饱和度均 `<= 8%`，文本及控件满足 WCAG AA 对比度。
- **等宽数字排版**：时间码、分辨率、随机种子、Token 计数等统一使用 `.studio-tabular` / `STUDIO_TABULAR_STYLE`（`font-variant-numeric: tabular-nums` + 等宽字体栈）。
- **双语门禁**：所有界面中文源文通过 `t('...')` 包装，并在 `src/locales/*.ts` 提供对应英文译文，提交前须通过 `node ../scripts/i18n_check.cjs` 静态门禁。
