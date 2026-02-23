# 前端界面体验优化方案 (Frontend UI Optimization Plan)

根据您提供的截图反馈和源码分析，这三个问题确实是用户体验上的痛点，我给出了详细的原因分析和修复方案，请您过目：

---

## 1. 找不到添加竞争对手的入口 (Missing "Add" CTA)

* **原因分析**: 目前 `/dashboard` 看板只要发现库里有竞争对手数据（比如 OpenAI/Anthropic），就会进入网格渲染模式，覆盖了原本空状态下的 "Add Competitor" 引导卡片。
* **改进方案**:
  * 在仪表盘的顶部（Header 区域）右侧，增加一个显眼的固定的 `+ 添加竞争对手 (Add Competitor)` 黑色主按钮。
  * 点击按钮可以直接跳转到 `/dashboard/settings` 页面（或者弹出一个新建弹窗），让用户任何时候都能继续添加新对手。

## 2. 侧边栏 Logo 无法退回首页 (Logo Navigation Bug)

* **原因分析**: 查看 `/dashboard/layout.tsx` 代码，目前左上角 `DevKit Suite` 的 Logo 配置的链接是 `href="/dashboard"`，所以点击后一直原地刷新，无法退出到 Landing Page（官网首页）。
* **改进方案**:
  * 修改全局及 Dashboard 的导航栏，将 Logo 的 `Link` 组件属性改为 `href="/"`。
  * 补充面包屑（Breadcrumb）机制或左侧独立一个 `返回首页 (Back to Home)` 的显式按钮，确保深层页面都有退出通道。

## 3. 中英文切换后，黑色主题变白 (Theme DOM Wipe Bug)

* **原因分析**: 这是一个由于 Next.js 14+ App Router 和 `next-themes` 插件冲突导致的深层 Bug。
  * 目前网站默认使用 Dark Mode。`next-themes` 组件会将暗色 class (`class="dark"`) 自动注入到最外层的 `<html>` 标签上。
  * 但是，当我们使用 `LanguageSwitcher` 侧边栏切换语言时（例如从 `/zh` 路由跳去 `/en`），Next.js 的 React 引擎发现 `<html>` 的 `lang` 属性变了，由于它不知道内部 `class="dark"` 的存在，**React 在重绘时把整个 html 的 class 全清空了！** 这导致页面被强制扒掉了暗色外套，恢复成浏览器原生的白色。
* **改进方案**:
  * **根本修复**: 修改全局布局的 `<ThemeProvider>`，手动强制 Next.js 保留主题。我们可以通过将 `ThemeProvider` 的主题挂载点从 `<html>` 下放到 `<body>` 或者内部的 `<div id="app-root">`，避开 React 根节点属性刷新引发的清洗。（因为只支持暗色，也可以先激进点在 html 写死暗色类名）。

---

### 👉 下一步行动 (Action)

如果您觉得上述思路可行，我将：

1. 立马修改并测试 `dashboard/layout.tsx` 和 `dashboard/page.tsx`。
2. 修复 `layout.tsx` 中 `next-themes` 的 Hydration Bug。
3. 把前端代码推向线上，并带上多语言的适配！

请告诉我是否可以按照这个方案马上开始动工修改？
