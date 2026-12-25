# 性能评测

`eval/` 是开发期基准工具，不参与治理图编排，也不进入 npm 发布包。脚本只测量只读命令，不修改仓库状态：合成图写在系统临时目录，运行结束即删除。

## 前置条件

- Go 1.24+
- 在仓库根目录运行

## CLI 命令耗时

测量只读子命令的 wall-clock 延迟，预热后多次采样，输出 min/p50/p95/max/avg（单位 ms）：

```sh
./eval/bench-cli.sh
./eval/bench-cli.sh -runs 100 -warmup 5
./eval/bench-cli.sh -csv > cli.csv
```

`docs HEAD`、`tests HEAD`、`refs` 与 `verify` 都是只读检查（`verify` 只读取 `.freshfish/confirmations/` 记录、不写入，bench 输出命令名为 `verify`），纳入基准；`confirm` 会写确认记录、`trigger` 会执行工作流命令，有副作用，刻意排除。`--auto` 基线解析（`FRESHFISH_BASE`/上游/`baseRef`）与显式 base 走同一套变更集逻辑，基准仍以 `HEAD` 为固定基线。

默认 `-parallel 1` 测的是无竞争下的单请求延迟；加 `-parallel 8` 会用 8 个 worker 并发采样，测竞争下的延迟与饱和行为，结果不与串行表混用（CSV 多一列 `parallel`）。

## 图规模伸缩

生成 N 个节点的合成治理图，测 `locate` / `index` / `check` 随规模增长的变化：

```sh
./eval/bench-scale.sh
./eval/bench-scale.sh -sizes 10,100,500 -runs 30
./eval/bench-scale.sh -csv > scale.csv
```

合成图的 `paths.json` 由被测二进制自身的 `index` 生成，保证索引格式与实现一致；生成阶段不计入采样。

## 直接调用

```sh
go build -o /tmp/freshfish ./cmd/freshfish
go run ./eval cli -bin /tmp/freshfish -runs 50
go run ./eval scale -bin /tmp/freshfish -sizes 10,200
```