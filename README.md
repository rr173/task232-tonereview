# 濒危语言声调证据复核台（task232-tonereview）

面向田野语言学家的全栈 Web 应用：导入词条发音片段与基频采样，按说话人基线归一化，
比较同一音段下候选声调的最小对立证据，研究者排除噪声片段、裁决对立关系并发布冻结分析版本。

## 业务闭环

1. 创建田野批次，录入说话人（含性别/年龄条件）。
2. 导入发音片段与基频采样（时间戳 + F0 Hz），同录音摘要幂等。
3. 按说话人重算基频基线（半音空间均值/标准差），片段轮廓 z-score 归一化。
4. 对同一音段的两两声调生成最小对立证据簇，标记噪声成员。
5. 研究者排除噪声、裁决对立（确认/否决/证据不足）。
6. 发布分析版本并冻结；冻结后不可再裁决，仅可 supersede 后被新版本替代。

## 状态机

- 田野批次：collecting -> pending_review -> published -> archived
- 发音片段：pending -> usable / noisy -> excluded
- 声调对立：candidate -> confirmed / rejected / insufficient
- 分析版本：draft -> shared -> frozen -> superseded

## 标准命令

```bash
CGO_ENABLED=0 GOTOOLCHAIN=local go build ./...
CGO_ENABLED=0 GOTOOLCHAIN=local go vet   ./...
CGO_ENABLED=0 GOTOOLCHAIN=local go test  ./...
go run ./cmd/tonereview --smoke-test
go run ./cmd/tonereview --addr :8080 --db ./tonereview.db
```

## API 入口（前缀 /api）

启动服务后访问 `http://localhost:8080/` 可打开内置复核页面。页面提供批次创建、服务健康检查和批次浏览，并引导研究者继续从 API 完成说话人、片段、基频、对立和版本复核。

| 能力 | 入口 |
| --- | --- |
| 批次 | POST/GET /api/batches，GET/PATCH /api/batches/{id}，POST /api/batches/{id}/archive |
| 批次统计 | GET /api/batches/{id}/stats |
| 说话人 | POST/GET /api/batches/{id}/speakers，POST /api/speakers/{id}/baseline/recompute |
| 片段 | POST/GET /api/batches/{id}/utterances，GET/PATCH /api/utterances/{id}，POST /api/utterances/{id}/f0 |
| 归一化 | POST /api/batches/{id}/normalize，GET /api/utterances/{id}/normalized |
| 对立 | POST /api/batches/{id}/oppositions/generate，GET /api/batches/{id}/oppositions，GET /api/oppositions/{id}，POST /api/oppositions/{id}/rule |
| 版本 | POST/GET /api/batches/{id}/versions，GET /api/versions/{id}，POST /api/versions/{id}/freeze，POST /api/versions/{id}/supersede |
| 健康 | GET /api/health |

## 持久化

SQLite（modernc.org/sqlite 纯 Go 驱动）：field_batches、speakers、utterances、f0_samples、
tone_oppositions、opposition_evidence、rulings、analysis_versions、version_items。
片段按采样摘要幂等；冻结版本不可修改，仅可被替代版本取代。

## Docker

```bash
bash build_benzhi_docker.sh tonereview linux/amd64
bash build_benzhi_docker.sh tonereview linux/arm64
docker run --rm tonereview --smoke-test
```
