# Freshfish 文档站

本站是 Freshfish 的 VitePress 文档站，作为独立包放在 `app/docs`，不污染仓库根的前端工具链。

本站根目录就是 VitePress 源目录：`index.md` 与 `guide/` 为内容页，`.vitepress/` 为配置与主题，`public/` 为静态资源（含 `freshfish-logo.svg` 与 `freshfish-logo.png`）。内容以索引化方式指向仓库真实文件（[README.md](https://github.com/NoelOrin/Freshfish/blob/release/README.md)、[AGENTS.md](https://github.com/NoelOrin/Freshfish/blob/release/AGENTS.md)、[skills/freshfish/SKILL.md](https://github.com/NoelOrin/Freshfish/blob/release/skills/freshfish/SKILL.md)、`.freshfish/nodes/`），治理定义仍是唯一来源。

治理模型页的层表由 `guide/governance.data.ts` 在构建时从 `.freshfish/nodes` 生成（节点数、节点 ID、知识字段），不手写。

## 本地开发

依赖的 pnpm 版本由 `package.json` 的 `packageManager` 指定（pnpm@11.28.5，需要 Node.js 22+）；CI 的 pnpm/action-setup 通过 `package_json_file` 读它，并设 Node 22。

在本目录（`app/docs`）下运行：

```sh
pnpm install
pnpm dev       # 本地预览
pnpm build     # 静态构建，产物在 .vitepress/dist
pnpm preview   # 预览构建产物
```

`base: '/Freshfish/'`（见 `.vitepress/config.mts`）对应 GitHub Pages 项目站路径，本地 dev/preview 也带该前缀；不要改成 `/`，否则线上 CSS/JS 会 404。

## 版本同步

推送正式版 `vX.Y.Z` 标签时，CI 会重新构建本站并部署到 `gh-pages`，使文档与版本一起更新；RC 标签（`vX.Y.Z-rc.N`）不部署本站，也可在 GitHub Actions 中手动触发。部署并发组按 `github.ref_name` 隔离，feature 推送不会取消进行中的 release 部署（见 `.github/workflows/docs.yml`）。
