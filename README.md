# 18｜【纯后端API】长者配餐配送调度服务

开发一个不包含界面的社区长者配餐服务端程序，贯通用餐人档案、菜单发布、订餐和配送签收流程，供社区工作人员、配餐员及配送终端调用。核心程序以 Go 编写，业务数据存入 MySQL，固定监听 8123 端口。设计长者、饮食标签、每日菜单、订餐单、配送任务和签收记录等实体，提供新增、详情、修改、软归档及分页查询接口；订餐列表支持按配送日期、餐次、社区片区、配送员和状态筛选。长者档案需校验姓名、联系电话和地址，停用档案不得下单；菜单日期不得早于当天，同一日期与餐次只能发布一份启用菜单。创建订餐时验证菜单可用、份数在一至十之间，并检查长者的忌口标签与菜品过敏标签，存在冲突时返回明确校验信息。确认订餐后生成配送任务，任务可分派给启用的配送员，签收时记录实际时间、签收方式和备注；拒收必须填写原因，已签收任务不得重复处理。订单确认、任务生成、取消和签收使用事务，状态迁移验证前置状态。提供今日餐数、待分派任务、配送完成率和各片区订餐汇总接口。档案采用软删除，订单、配送与签收历史长期保留，关键变更记录操作者。统一响应和错误码，提供迁移、健康检查、请求日志及流程测试，全部代码不超过 3000 行。交付独立多阶段 Dockerfile，按目标平台编译并支持 linux/arm64、linux/amd64，EXPOSE 8123；数据库配置通过环境变量传入，并附 benzhi.Dockerfile、构建脚本与 README 示例。

## 迭代一：周期订餐（订餐方案与按日生成）

在原有订餐流程之上新增**周期订餐方案**：为长者定义一段生效日期区间、每周哪几天用餐、每天哪些餐次（每餐次份数 1–10）及默认备注，随后可按指定日期一次性为所有匹配的有效方案批量生成订单。

- **订餐方案** `meal_plans`：长者、生效日期、结束日期、星期规则、默认备注、状态（active/paused，归档为软删除）。
- **方案餐次** `plan_meals`：每个方案多个餐次，含 meal_type、portions、note。
- **生成记录** `generation_logs`：逐项记录每次生成的结果（success/skipped/failed），`(plan_id, serve_date, meal_type)` 唯一，保证幂等。

**接口：**

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/v1/meal-plans` | 创建方案（校验长者启用、日期范围、份数、星期规则） |
| PUT | `/api/v1/meal-plans/{id}` | 修改方案（同上校验） |
| GET | `/api/v1/meal-plans/{id}` | 方案详情 |
| GET | `/api/v1/meal-plans` | 分页查询（支持 `elder_id`、`status`） |
| POST | `/api/v1/meal-plans/{id}/pause` | 暂停 |
| POST | `/api/v1/meal-plans/{id}/resume` | 恢复（不补过去） |
| DELETE | `/api/v1/meal-plans/{id}` | 归档（软删除） |
| POST | `/api/v1/meal-plans/generate` | 指定日期批量生成订单（body `{"serve_date":"YYYY-MM-DD"}`） |
| GET | `/api/v1/stats/meal-plans` | 有效方案数 + 未来七日预计餐数 |

**生成规则：** 仅处理当日星期匹配、日期范围内、状态为 active 且未归档的方案；按当日启用菜单重新校验饮食标签冲突；同方案+日期+餐次幂等（已成功则跳过）；暂停期间不生成，恢复不补过去；订单与逐项生成记录处于同一事务（逐项事务，单项失败不影响其他项）；响应给出 `success/skipped/failed` 逐项明细。**本迭代不包含配送批次与补贴功能。**

## 运行

```bash
export DB_HOST=127.0.0.1 DB_PORT=3306 DB_USER=root DB_PASSWORD=secret DB_NAME=elderly_meal
go run ./cmd/server
go test ./...
```

服务启动时自动执行 `internal/migrate/*.sql`（`0001_init.sql`、`0002_meal_plans.sql`）。主要接口包括 `/api/v1/elders`、`/api/v1/tags`、`/api/v1/menus`、`/api/v1/orders`、`/api/v1/meal-plans`、`/api/v1/delivery-persons`、`/api/v1/tasks` 和 `/api/v1/stats/*`，成功响应统一为 `{code,message,data}`。

## 示例

```bash
curl http://localhost:8123/health
curl -X POST http://localhost:8123/api/v1/elders -H 'Content-Type: application/json' -H 'X-Operator: clerk01' -d '{"name":"张阿姨","phone":"13800000000","address":"幸福路1号","community_area":"东区"}'
curl 'http://localhost:8123/api/v1/orders?page=1&size=20&serve_date=2026-08-17&status=pending'
curl 'http://localhost:8123/api/v1/stats/today-meals'

# 创建周期方案（周一三五，早午餐）
curl -X POST http://localhost:8123/api/v1/meal-plans -H 'Content-Type: application/json' -H 'X-Operator: clerk01' -d '{
  "elder_id":1,"effective_date":"2026-08-17","end_date":"2026-09-17",
  "weekdays":[1,3,5],"default_note":"少盐",
  "meals":[{"meal_type":"breakfast","portions":1},{"meal_type":"lunch","portions":2}]
}'
# 按日期批量生成
curl -X POST http://localhost:8123/api/v1/meal-plans/generate -H 'Content-Type: application/json' -H 'X-Operator: clerk01' -d '{"serve_date":"2026-08-17"}'
# 有效方案数与未来七日预计餐数
curl 'http://localhost:8123/api/v1/stats/meal-plans'
```

## 测试

```bash
export TEST_DB_DSN="root:secret@tcp(127.0.0.1:3306)/elderly_meal?parseTime=true&loc=Local&charset=utf8mb4&multiStatements=true"
go test ./...
```

数据库测试在 `TEST_DB_DSN` 未设置或不可达时自动跳过；设置后会覆盖订餐主流程、周期方案校验、状态流转、按日生成（成功/幂等跳过/菜单缺失/饮食冲突/暂停/星期不匹配/越界/历史日期拒绝）与统计等场景。

## Docker

```bash
docker buildx build --platform linux/arm64,linux/amd64 -t elderly-meal-api:latest .
docker run --rm -p 8123:8123 -e DB_HOST=mysql -e DB_USER=root -e DB_PASSWORD=secret -e DB_NAME=elderly_meal elderly-meal-api:latest
./build_benzhi_docker.sh elderly-meal-eval linux/arm64
./build_benzhi_docker.sh elderly-meal-eval linux/amd64
```
