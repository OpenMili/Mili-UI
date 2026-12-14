# Mili-UI · Atlas

独立交互原型。直接打开 `docs/concept/index.html` 即可体验。所有节点、主机状态、延迟、图表和订阅都是示例，复制内容使用保留的 `.invalid` 域名。页面没有接入管理 API，刷新后恢复初始状态。

从项目根目录运行以下命令可重新生成单文件预览，依赖来自现有 `web/node_modules`。

```sh
pnpm --dir web exec tsc --project concept/tsconfig.json
node web/concept/build.mjs
```

- `Atlas.tsx` 包含主导航、预览状态和列表页。
- `AtlasMap.tsx` 根据示例城市绘制路线，地图内的光点是示意动画，可以在外观偏好中关闭。
- `Trend.tsx` 提供不同时间范围的示例曲线。
- `assets/land.json` 是从 Natural Earth 陆地轮廓（world-atlas 2.0.2 的 land-50m）预计算的点阵行数据。投影从西经 32 度起向东覆盖 341 度，北纬 74 度至南纬 58 度。
- 字体、地理数据及库的许可说明包含在离线文件中。
