import { defineConfig } from 'vitepress'

export default defineConfig({
  base: '/Freshfish/',
  title: 'Freshfish',
  description: '仓库治理门控 CLI：定位归属、提醒复核文档、判定交付门禁。',
  lang: 'zh-CN',
  lastUpdated: true,
  cleanUrls: true,
  themeConfig: {
    logo: '/freshfish-logo.svg',
    nav: [
      { text: '指南', link: '/guide/' },
      { text: '命令参考', link: '/guide/commands' },
      { text: '治理模型', link: '/guide/governance' },
      { text: 'GitHub', link: 'https://github.com/NoelOrin/Freshfish' },
    ],
    sidebar: {
      '/guide/': [
        {
          text: '使用指南',
          items: [
            { text: '快速开始', link: '/guide/' },
            { text: '命令参考', link: '/guide/commands' },
            { text: '四层治理模型', link: '/guide/governance' },
            { text: '接入下游仓库', link: '/guide/integrate' },
            { text: '文档复核门控', link: '/guide/doc-gate' },
            { text: '外部 hook 接入', link: '/guide/hooks' },
          ],
        },
      ],
    },
    search: { provider: 'local' },
    socialLinks: [
      { icon: 'github', link: 'https://github.com/NoelOrin/Freshfish' },
    ],
    footer: {
      message: '治理定义随仓库存放于 .freshfish/，与代码一起纳入版本控制。',
    },
  },
})
