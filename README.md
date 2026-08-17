# 18｜【纯后端API】长者配餐配送调度服务

开发一个不包含界面的社区长者配餐服务端程序，贯通用餐人档案、菜单发布、订餐和配送签收流程，供社区工作人员、配餐员及配送终端调用。核心程序以 Go 编写，业务数据存入 MySQL，固定监听 8123 端口。设计长者、饮食标签、每日菜单、订餐单、配送任务和签收记录等实体，提供新增、详情、修改、软归档及分页查询接口；订餐列表支持按配送日期、餐次、社区片区、配送员和状态筛选。长者档案需校验姓名、联系电话和地址，停用档案不得下单；菜单日期不得早于当天，同一日期与餐次只能发布一份启用菜单。创建订餐时验证菜单可用、份数在一至十之间，并检查长者的忌口标签与菜品过敏标签，存在冲突时返回明确校验信息。确认订餐后生成配送任务，任务可分派给启用的配送员，签收时记录实际时间、签收方式和备注；拒收必须填写原因，已签收任务不得重复处理。订单确认、任务生成、取消和签收使用事务，状态迁移验证前置状态。提供今日餐数、待分派任务、配送完成率和各片区订餐汇总接口。档案采用软删除，订单、配送与签收历史长期保留，关键变更记录操作者。统一响应和错误码，提供迁移、健康检查、请求日志及流程测试，全部代码不超过 3000 行。交付独立多阶段 Dockerfile，按目标平台编译并支持 linux/arm64、linux/amd64，EXPOSE 8123；数据库配置通过环境变量传入，并附 benzhi.Dockerfile、构建脚本与 README 示例。

## 运行

```bash
export DB_HOST=127.0.0.1 DB_PORT=3306 DB_USER=root DB_PASSWORD=secret DB_NAME=elderly_meal
go run ./cmd/server
go test ./...
```

服务启动时自动执行 `internal/migrate` 下的增量迁移（`0001_init.sql`、`0002_delivery_batches.sql`）。主要接口包括 `/api/elders`、`/api/tags`、`/api/menus`、`/api/orders`、`/api/delivery-persons`、`/api/tasks`、`/api/batches`、`/api/sign-offs` 和 `/api/stats/*`，成功响应统一为 `{code,message,data}`。

## 迭代二：配送批次

在现有配送任务上新增配送批次（`delivery_batches`）、批次任务明细（`delivery_batch_tasks`）和路线节点（`delivery_route_nodes`），并为配送员增加可维护的单次配送上限（`delivery_persons.max_per_delivery`）。核心规则：

- 创建批次时指定配送日期、餐次、社区片区，餐次必须为 breakfast/lunch/dinner；可选在创建或之后分派启用状态的配送员。
- 添加/移除/重排任务与设置路线节点仅在批次为 `draft` 时允许；路线节点序号必须从 1 连续且不可重复。
- 创建或添加任务时只能选择订单已确认且未加入其他有效批次（draft/delivering）的配送任务；批次任务总数不得超过分派配送员的单次配送上限。
- 开始配送（`draft` → `delivering`）后禁止添加/移除/重排任务，并在事务内将批次内所有任务分派给该配送员。
- 配送中可登记单个任务签收、拒收或联系不上（拒收与联系不上需填写原因），批次任务明细与配送任务状态在同一事务内同步。
- 所有任务签收或登记异常后方可结束批次（`delivering` → `finished`）；批次状态变化均在事务内同步任务状态并写操作记录。
- 新增 `GET /api/v1/stats/batch-area` 按社区片区统计平均配送时长（分钟）与批次完成率。

### 批次接口示例

```bash
# 创建批次
curl -X POST http://localhost:8123/api/v1/batches -H 'Content-Type: application/json' -H 'X-Operator: clerk01' -d '{"serve_date":"2026-08-17","meal_type":"lunch","community_area":"东区"}'
# 查询可加入批次的配送任务
curl 'http://localhost:8123/api/v1/batches/eligible-tasks?meal_type=lunch&community_area=东区'
# 添加任务、设置路线节点、分派配送员、开始配送
curl -X POST http://localhost:8123/api/v1/batches/{id}/tasks -H 'Content-Type: application/json' -H 'X-Operator: clerk01' -d '{"task_id":1}'
curl -X PUT http://localhost:8123/api/v1/batches/{id}/route-nodes -H 'Content-Type: application/json' -d '{"nodes":[{"seq":1,"name":"东门","address":"幸福路1号","community_area":"东区"}]}'
curl -X POST http://localhost:8123/api/v1/batches/{id}/assign -H 'Content-Type: application/json' -d '{"delivery_person_id":1}'
curl -X POST http://localhost:8123/api/v1/batches/{id}/start -H 'X-Operator: rider01'
# 登记单个任务结果并结束批次
curl -X POST http://localhost:8123/api/v1/batches/{id}/tasks/{task_id}/result -H 'Content-Type: application/json' -d '{"result":"signed","note":"本人签收"}'
curl -X POST http://localhost:8123/api/v1/batches/{id}/end -H 'X-Operator: rider01'
# 片区统计
curl 'http://localhost:8123/api/v1/stats/batch-area'
```

## 示例

```bash
curl http://localhost:8123/health
curl -X POST http://localhost:8123/api/elders -H 'Content-Type: application/json' -H 'X-Operator: clerk01' -d '{"name":"张阿姨","phone":"13800000000","address":"幸福路1号","community_area":"东区"}'
curl 'http://localhost:8123/api/orders?page=1&size=20&serve_date=2026-08-17&status=pending'
curl 'http://localhost:8123/api/stats/today-meals'
```

## Docker

```bash
docker buildx build --platform linux/arm64,linux/amd64 -t elderly-meal-api:latest .
docker run --rm -p 8123:8123 -e DB_HOST=mysql -e DB_USER=root -e DB_PASSWORD=secret -e DB_NAME=elderly_meal elderly-meal-api:latest
./build_benzhi_docker.sh elderly-meal-eval linux/arm64
./build_benzhi_docker.sh elderly-meal-eval linux/amd64
```
