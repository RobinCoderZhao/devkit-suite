# JD Cloud (京东云) 商业化监控分析与自动化方案

## 1. 网站结构与高价值商业页面分析

根据对 `https://www.jdcloud.com/` 的探测与分析，京东云作为一家大型综合性公有云厂商，其官网包含了大量营销内容（跑马灯、活动 Banner、通稿）。如果要获取**真正有商业价值的信息（竞品商业动作、价格战、新核弹级产品发布）**，我们需要将监控目标从“网站首页”下钻到以下深水区页面：

### 🎯 高价值监控目标池 (High-Value Targets)

| 商业信息维度 | 典型页面 / URL 路径特征 | 监控价值 |
| :--- | :--- | :--- |
| **价格体系与计费标准** | `https://www.jdcloud.com/cn/calculator` (价格计算器)<br>`https://www.jdcloud.com/cn/products/virtual-machines` (具体产品页的定价Tab) | **最高 (CRITICAL)**<br>可以直接感知京东云是否在打“价格战”（例如突发降价、新增包年巨额折扣），这对竞品定价策略至关重要。 |
| **核心 AI/大模型战略** | `https://www.jdcloud.com/cn/products/joyscale` (智算服务)<br>`https://www.jdcloud.com/cn/products/jdaip` (模型服务 MlaaS) | **高 (IMPORTANT)**<br>追踪其在算力储备（万卡集群）、新模型上线（如 JoyAI-LLM）的战略发力点。 |
| **API 与产品发布动态** | `https://docs.jdcloud.com/cn/release-notes` (产品发布说明)<br>`https://docs.jdcloud.com/cn/.../api-reference` (API参考) | **高 (IMPORTANT)**<br>开发者视角的最前沿情报，能看到未大肆宣传但已灰度上线的新特性、API 参数变更或旧功能废弃。 |
| **大促与限时特惠** | `https://www.jdcloud.com/cn/pages/cloudpromotion`<br>`https://www.jdcloud.com/cn/pages/enterprise` | **中 (MEDIUM)**<br>了解其短期的促销获客手段（如云主机 68元/年）。 |

---

## 2. 自动化监控方案设计 (Automated Monitoring Strategy)

对于京东云这类典型的以 React/Vue 构建的大型单页应用（SPA）和云控制台，传统的静态 HTML HTTP GET 抓取（如 `curl`）往往只能拿到一个挂载节点（`<div id="root"></div>`），无法获取真实定价数据。

结合我们现有的 `WatchBot` 架构，我建议采用以下升级维度的自动化监控方案：

### 方案 A：针对文档和产品页（文本驱动）—— 优化现有的 WatchBot 引擎

产品发布页和详情页通常有较好的 SEO（服务端渲染 SSR）。完全可以复用我们目前的系统：

1. **录入目标**：将 `https://docs.jdcloud.com/...` 和 `https://www.jdcloud.com/cn/products/joyscale` 加入目标库。
2. **DOM 净洗**：利用现有的 `scraper.ExtractText` 剔除 `nav`, `footer`, `script`，只提取核心 Markdown。
3. **LLM 商业透镜**：使用我们刚刚升级的 `watchbot.go` Prompt，让大模型过滤掉页面 UI 改版噪音，只输出 `【新增功能】` 或 `【定价变化】`。

### 方案 B：针对“价格计算器”等动态页面 —— 无头浏览器（Headless Browser）+ API 拦截

价格计算器页面的价格数据通常是通过 XHR/Fetch 异步请求后台 API 得到的。

1. **引入 Playwright/Puppeteer**：系统后端集成一个轻量级的 Headless 抓取微服务。
2. **页面渲染与等待**：访问 `https://www.jdcloud.com/cn/calculator`，等待 `networkidle`（网络请求结束）。
3. **DOM 抓取或 API 拦截**：
   - *降级解法*：渲染完全后，抓取最终呈现在 DOM 树中的总价字符串。
   - *高级解法*：直接在 Puppeteer 层拦截带有 `price` 或 `calculate` 关键字的 HTTP Response JSON 报文，监控底层计费因子的变化。

### 方案 C：深层逻辑与配额限制 —— 模拟登录 (Session Replay)

某些高维度的 API 调用配额或内测模型报价，只在登录后的控制台 (`console.jdcloud.com`) 中可见。

- **机制**：通过 Browser Subagent 定期维护一个带有京东云登录 Cookie 的 Session。
- **流程**：携带有效 Cookie 定期请求控制台内的账单 API 或配额 API，Diff JSON 返回值。

---

## 3. 落地建议

为避免噪音轰炸，建议用户**不要**直接监控 `www.jdcloud.com` 首页，而是将以下三个精准 URL 加入 `WatchBot`：

1. `https://docs.jdcloud.com/cn/virtual-machines/product-overview` (云主机动态)
2. `https://www.jdcloud.com/cn/products/gcs` (智算与大模型平台概览)
3. `https://www.jdcloud.com/cn/products/joyscale` (JoyScale AI算力集群)
这三个极具针对性的矛点，配合严格的大模型商业分析 Prompt，足以捕获京东云的核心异动。
