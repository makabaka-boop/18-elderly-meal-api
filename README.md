# 18｜【纯后端API】长者配餐配送调度服务

开发一个不包含界面的社区长者配餐服务端程序，贯通用餐人档案、菜单发布、订餐和配送签收流程，供社区工作人员、配餐员及配送终端调用。核心程序以 Go 编写，业务数据存入 MySQL，固定监听 8123 端口。设计长者、饮食标签、每日菜单、订餐单、配送任务和签收记录等实体，提供新增、详情、修改、软归档及分页查询接口；订餐列表支持按配送日期、餐次、社区片区、配送员和状态筛选。长者档案需校验姓名、联系电话和地址，停用档案不得下单；菜单日期不得早于当天，同一日期与餐次只能发布一份启用菜单。创建订餐时验证菜单可用、份数在一至十之间，并检查长者的忌口标签与菜品过敏标签，存在冲突时返回明确校验信息。确认订餐后生成配送任务，任务可分派给启用的配送员，签收时记录实际时间、签收方式和备注；拒收必须填写原因，已签收任务不得重复处理。订单确认、任务生成、取消和签收使用事务，状态迁移验证前置状态。提供今日餐数、待分派任务、配送完成率和各片区订餐汇总接口。档案采用软删除，订单、配送与签收历史长期保留，关键变更记录操作者。统一响应和错误码，提供迁移、健康检查、请求日志及流程测试，全部代码不超过 3000 行。交付独立多阶段 Dockerfile，按目标平台编译并支持 linux/arm64、linux/amd64，EXPOSE 8123；数据库配置通过环境变量传入，并附 benzhi.Dockerfile、构建脚本与 README 示例。

## 运行

```bash
export DB_HOST=127.0.0.1 DB_PORT=3306 DB_USER=root DB_PASSWORD=secret DB_NAME=elderly_meal
go run ./cmd/server
go test ./...
```

服务启动时自动执行增量迁移（`internal/migrate/0001_init.sql`、`0002_subsidy.sql`），并通过 `schema_migrations` 表记录已应用版本，确保每个迁移只执行一次。主要接口包括 `/api/v1/elders`、`/api/v1/tags`、`/api/v1/menus`、`/api/v1/orders`、`/api/v1/delivery-persons`、`/api/v1/tasks`、`/api/v1/sign-offs`、`/api/v1/subsidy/*` 和 `/api/v1/stats/*`，成功响应统一为 `{code,message,data}`。

> 金额一律使用整数分（cents），不存在任何浮点金额字段。菜单 `unit_price` 与订单 `original_amount`/`subsidy_amount`/`payable_amount` 均为分；旧请求未提供 `unit_price` 时默认 0，保持兼容。

## 示例

```bash
curl http://localhost:8123/health
curl -X POST http://localhost:8123/api/v1/elders -H 'Content-Type: application/json' -H 'X-Operator: clerk01' -d '{"name":"张阿姨","phone":"13800000000","address":"幸福路1号","community_area":"东区"}'
curl 'http://localhost:8123/api/v1/orders?page=1&page_size=20&serve_date=2026-08-17&status=pending'
curl 'http://localhost:8123/api/v1/stats/today-meals'
```

## 助餐补贴模块（迭代三）

补贴模块按「规则 → 月度账户 → 流水」三层组织，全部金额使用整数分：

- **补贴规则** `subsidy_rules`：按社区片区 `community_area`（空串匹配全部）与饮食标签 `tag_id`（0 匹配全部/无标签长者）配置每份抵扣金额 `deduction_per_portion` 与每月上限 `monthly_cap`，支持启停。
- **长者月度补贴账户** `subsidy_accounts`：每位长者每月仅一个账户（`uk_elder_month` 唯一约束），记录月度额度 `total_amount`、已用 `used_amount`、冻结 `frozen_amount`；可冻结/解冻。账户冻结后新订单不得使用补贴，但历史流水保留。
- **补贴流水** `subsidy_txns`：账户开通、额度调整、冻结、释放、核销每一笔都写流水，并记录操作后的剩余额度 `balance_after`。

确认订餐时，在同一事务内按长者片区和标签匹配启用的规则，确定可抵扣金额（不超过订单原价与账户剩余额度），冻结额度、更新订单金额、写冻结流水并完成原有的确认/配送任务生成；取消订单时在原取消事务内释放冻结并写释放流水；签收成功时把冻结转为实际使用并写使用流水，拒收时释放冻结且不计已使用额度。账户采用行锁（`FOR UPDATE`）加带条件 `UPDATE` 保证并发确认不突破月度额度、不产生重复冻结。

```bash
# 规则：东片区每份抵扣 300 分，月度上限 2000 分
curl -X POST http://localhost:8123/api/v1/subsidy/rules -H 'Content-Type: application/json' -H 'X-Operator: admin' \
  -d '{"name":"east-all","community_area":"东区","tag_id":0,"deduction_per_portion":300,"monthly_cap":2000}'
# 开通账户（未传 total_amount 时按匹配规则的上限自动取值）
curl -X POST http://localhost:8123/api/v1/subsidy/accounts -H 'Content-Type: application/json' -H 'X-Operator: clerk' \
  -d '{"elder_id":1,"month":"2026-08"}'
# 额度调整（正负 delta，自动写 adjust 流水）
curl -X POST http://localhost:8123/api/v1/subsidy/accounts/1/adjust -H 'Content-Type: application/json' -H 'X-Operator: admin' \
  -d '{"delta":500,"note":"临时增补"}'
# 流水分页 / 月度汇总 / 月度使用率 / 异常调整统计
curl 'http://localhost:8123/api/v1/subsidy/txns?account_id=1&page=1&page_size=20'
curl 'http://localhost:8123/api/v1/subsidy/txns/summary?month=2026-08'
curl 'http://localhost:8123/api/v1/subsidy/stats/monthly-usage?month=2026-08'
curl 'http://localhost:8123/api/v1/subsidy/stats/adjustments?month=2026-08'
```

## Docker

```bash
docker buildx build --platform linux/arm64,linux/amd64 -t elderly-meal-api:latest .
docker run --rm -p 8123:8123 -e DB_HOST=mysql -e DB_USER=root -e DB_PASSWORD=secret -e DB_NAME=elderly_meal elderly-meal-api:latest
./build_benzhi_docker.sh elderly-meal-eval linux/arm64
./build_benzhi_docker.sh elderly-meal-eval linux/amd64
```
