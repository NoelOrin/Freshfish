# Freshfish 死鱼 Logo 设计

## 意图

为 Freshfish 提供一条简洁的死鱼标识：米白鱼身配粗黑描边，鱼眼为十字（X），带笑弧与鳃线，鱼尾下折，轮廓朝右下展开。

## 目标

- 鱼的主体轮廓清晰，缩小到 favicon 尺寸仍能识别为鱼。
- 单色系线条加米白填充，浅色与深色背景都能直接使用。
- 保留十字眼与死鱼语义，不依赖文字或徽章底。

## 非目标

- 不画咬痕剖面、鱼肉或外露鱼骨。
- 不增加文字、圆形徽章背景或复杂阴影。
- 不做多套配色变体。

## 交付

- `app/docs/public/freshfish-logo.png`：512×512 透明底 PNG，从原预览去背精确保留米白填充与黑线。
- `app/docs/public/freshfish-logo.svg`：同轮廓与坐标的矢量版，`viewBox="0 0 512 512"`。
- VitePress 在 `app/docs/.vitepress/config.mts` 的 `themeConfig.logo` 与首页 `hero.image` 引用 `/freshfish-logo.svg`。

两份资源保持同一轮廓与内部线条坐标；改任一处时同步另一处，并通过 Freshfish 文档引用与交付门禁。
