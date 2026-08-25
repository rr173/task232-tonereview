基于 Go 实现的濒危语言声调证据复核 Web 项目，一款后端服务，完成田野录音基频轨迹的说话人归一化、最小对立证据簇比较与声调裁决版本冻结。

# BENZHI 评测说明

## 项目类型

濒危语言声调证据复核台（task232-tonereview）：面向田野语言学家的全栈 Web 应用。研究者导入词条发音片段与基频采样，服务按说话人基线归一化基频轮廓，比较同一音段下候选声调的最小对立证据，研究者排除噪声片段、裁决对立关系并发布冻结分析版本。

## 标准命令

```bash
CGO_ENABLED=0 GOTOOLCHAIN=local go build ./...
CGO_ENABLED=0 GOTOOLCHAIN=local go vet   ./...
CGO_ENABLED=0 GOTOOLCHAIN=local go test  ./...
go run ./cmd/tonereview --smoke-test
go run ./cmd/tonereview --addr :8080 --db ./tonereview.db
```

启动服务后访问 `http://localhost:8080/` 可打开内置声调证据复核页面；页面会调用 `/api/health` 和 `/api/batches`，并支持创建田野批次。

## API 入口（前缀 /api）

| 能力 | 入口 |
| --- | --- |
| 田野批次管理 | POST/GET /api/batches，GET/PATCH /api/batches/{id} |
| 批次归档 | POST /api/batches/{id}/archive |
| 说话人基线 | POST/GET /api/batches/{id}/speakers，POST /api/speakers/{id}/baseline/recompute |
| 发音片段 | POST/GET /api/batches/{id}/utterances，GET/PATCH /api/utterances/{id} |
| 基频采样写入 | POST /api/utterances/{id}/f0 |
| 归一化 | POST /api/batches/{id}/normalize，GET /api/utterances/{id}/normalized |
| 最小对立生成 | POST /api/batches/{id}/oppositions/generate，GET /api/batches/{id}/oppositions |
| 对立详情与裁决 | GET /api/oppositions/{id}，POST /api/oppositions/{id}/rule |
| 分析版本 | POST/GET /api/batches/{id}/versions，GET /api/versions/{id}，POST /api/versions/{id}/freeze，POST /api/versions/{id}/supersede |
| 统计与健康 | GET /api/batches/{id}/stats，GET /api/health |

## --smoke-test 契约

不启动长驻服务；真实创建批次、说话人、两条发音片段与基频采样，执行归一化、对立生成与裁决，发布并冻结分析版本，关闭并重开同一数据库验证持久化与重启恢复，最后以 0 退出码结束。

## Docker 双架构

```bash
bash build_benzhi_docker.sh tonereview linux/amd64
bash build_benzhi_docker.sh tonereview linux/arm64
docker run --rm tonereview --smoke-test
```

## 持久化

SQLite（modernc.org/sqlite 纯 Go 驱动，CGO_ENABLED=0）：field_batches、speakers、utterances、f0_samples、tone_oppositions、opposition_evidence、rulings、analysis_versions、version_items。片段摘要幂等写入；冻结版本不可修改，仅可被替代版本取代。
