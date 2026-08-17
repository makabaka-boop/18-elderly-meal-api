# 18｜【纯后端API】长者配餐配送调度服务

开发一个不包含界面的社区长者配餐服务端程序，贯通用餐人档案、菜单发布、订餐和配送签收流程，供社区工作人员、配餐员及配送终端调用。核心程序以 Go 编写，业务数据存入 MySQL，固定监听 8123 端口。设计长者、饮食标签、每日菜单、订餐单、配送任务和签收记录等实体，提供新增、详情、修改、软归档及分页查询接口；订餐列表支持按配送日期、餐次、社区片区、配送员和状态筛选。长者档案需校验姓名、联系电话和地址，停用档案不得下单；菜单日期不得早于当天，同一日期与餐次只能发布一份启用菜单。创建订餐时验证菜单可用、份数在一至十之间，并检查长者的忌口标签与菜品过敏标签，存在冲突时返回明确校验信息。确认订餐后生成配送任务，任务可分派给启用的配送员，签收时记录实际时间、签收方式和备注；拒收必须填写原因，已签收任务不得重复处理。订单确认、任务生成、取消和签收使用事务，状态迁移验证前置状态。提供今日餐数、待分派任务、配送完成率和各片区订餐汇总接口。档案采用软删除，订单、配送与签收历史长期保留，关键变更记录操作者。统一响应和错误码，提供迁移、健康检查、请求日志及流程测试，全部代码不超过 3000 行。交付独立多阶段 Dockerfile，按目标平台编译并支持 linux/arm64、linux/amd64，EXPOSE 8123；数据库配置通过环境变量传入，并附 benzhi.Dockerfile、构建脚本与 README 示例。

## 运行

```bash
export DB_HOST=127.0.0.1 DB_PORT=3306 DB_USER=root DB_PASSWORD=secret DB_NAME=elderly_meal
go run ./cmd/server
go test ./...
```

服务启动时自动执行 `migrations/0001_init.sql`。主要接口包括 `/api/elders`、`/api/tags`、`/api/menus`、`/api/orders`、`/api/delivery-persons`、`/api/tasks`、`/api/sign-offs` 和 `/api/stats/*`，成功响应统一为 `{code,message,data}`。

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
