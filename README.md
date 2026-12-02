# operation-service 开发记录

`operation-service` 接收运营端的申诉审核请求，通过 gRPC 调用 Review 服务的 `AuditAppeal`，再把审核结果返回给调用方。

```text
HTTP / gRPC → OperationService → OperationUsecase → OperationRepo → Review gRPC
```

下面根据当前源码与 Kratos 脚手架的差异，按从零复现所需的顺序记录改动。

## 1. 创建项目

使用 Go 1.26 或更高版本。在项目目录的上一级执行以下命令。比对所用的模板版本是 `668d54a`。 [Kratos-Gen-Layout 模板源码](https://github.com/muouren17/Kratos-Gen-Layout/tree/668d54a146db2d7d15aac3f4fbfa01928a55b0ac)

```bash
kratos new --repo https://github.com/muouren17/Kratos-Gen-Layout.git --branch main operation-service
cd operation-service
git init
```

`kratos new` 生成项目骨架、Greeter 示例和生成命令。下文用「手写」标记项目新增并维护的源文件，用「修改模板」标记手动调整过的骨架文件，用「生成产物」标记由工具更新的文件。

## 2. 引入 Review 接口依赖

添加 `evaluation-apis` 子模块，仓库层使用其中的 Review gRPC 客户端。下面的命令新增 [`.gitmodules`](.gitmodules) 和子模块引用，并修改模板的 [`go.mod`](go.mod)。复现时使用当前项目固定的子模块提交。

```bash
git submodule add https://github.com/muouren17/evaluation-apis.git third_party/evaluation-apis
git -C third_party/evaluation-apis checkout --detach c69426097205569687738d34297bd51522d8d307
git add .gitmodules third_party/evaluation-apis

go mod edit -go=1.26 \
  -require=github.com/muouren17/evaluation-apis@v0.0.0 \
  -replace=github.com/muouren17/evaluation-apis=./third_party/evaluation-apis \
  -require=github.com/go-kratos/kratos/contrib/registry/consul/v3@v3.0.0-20261123032133-56cfd65deee9 \
  -require=github.com/hashicorp/consul/api@v1.34.2 \
  -require=buf.build/gen/go/bufbuild/protovalidate/protocolbuffers/go@v1.36.12-20260825204119-511051f7f437.2 \
  -require=google.golang.org/protobuf@v1.36.12 \
  -require=golang.org/x/tools@v0.45.0
```

`evaluation-apis` 是私有仓库。使用有访问权限的 GitHub 账号克隆本项目后，运行 `git submodule update --init --recursive` 初始化依赖。

## 3. 定义运营端审核接口

**手写** [`api/operation/v1/operation.proto`](api/operation/v1/operation.proto)。定义 `Operation.AuditAppeal`，并将它映射为 HTTP 的 `POST /o/v1/appeal/audit`。

```proto
syntax = "proto3";

package api.operation.v1;

import "google/api/annotations.proto";
import "buf/validate/validate.proto";

option go_package = "operation-service/api/operation/v1;v1";
option java_multiple_files = true;
option java_package = "api.operation.v1";

service Operation {
  rpc AuditAppeal(AuditAppealRequest) returns (AuditAppealReply) {
    option (google.api.http) = {
      post: "/o/v1/appeal/audit"
      body: "*"
    };
  }
}

message AuditAppealRequest {
  int64 appealID = 1 [(buf.validate.field).int64 = {gt: 0}];
  int64 reviewID = 2 [(buf.validate.field).int64 = {gt: 0}];
  int32 status = 3 [(buf.validate.field).int32 = {gt: 0}];
  string opUser = 4 [(buf.validate.field).string = {min_len: 2}];
  string opReason = 5 [(buf.validate.field).string = {min_len: 2}];
  optional string opRemarks = 6;
}

message AuditAppealReply {
  int64 appealID = 1;
  int32 status = 2;
}
```

**修改模板** [`buf.yaml`](buf.yaml)，在 `deps` 中追加 `buf.build/bufbuild/protovalidate`，用于解析 `buf.validate` 注解。首次执行时可用 `make init` 安装 Buf，并将 Go 的可执行文件目录加入 `PATH`。

```bash
buf dep update
make api
```

**生成产物** `buf dep update` 更新 `buf.lock`。`make api` 用 Protobuf、gRPC 和 Kratos HTTP 插件生成 `operation.pb.go`、`operation_grpc.pb.go`、`operation_http.pb.go`，并刷新 `openapi.yaml`。由于生成输入仍包含模板的 Greeter proto，OpenAPI 中也会保留示例路由条目，运行时注册见第 6 节。

## 4. 编写业务层和接口适配层

**手写** [`internal/biz/param.go`](internal/biz/param.go) 和 [`internal/biz/operation.go`](internal/biz/operation.go)。先定义业务参数与仓库接口，再通过 `NewBusinessUsecase` 注入仓库和日志。当前 `CreateAudit` 记录调试日志，并把参数和请求上下文交给仓库。

```go
type AuditAppealParam struct {
    AppealID int64
    ReviewID int64
    Status   int32
    OpUser   string
    OpReason string
}

type OperationRepo interface {
    AuditAppeal(context.Context, *AuditAppealParam) (int64, int32, error)
}

func (uc *OperationUsecase) CreateAudit(ctx context.Context, param *AuditAppealParam) (int64, int32, error) {
    uc.logger.DebugContext(ctx, "[biz] CreateAudit")
    return uc.repo.AuditAppeal(ctx, param)
}
```

**手写** [`internal/service/operation.go`](internal/service/operation.go)。让 `OperationService` 嵌入生成的 `pb.UnimplementedOperationServer`，通过 `NewOperationService` 注入 `*biz.OperationUsecase`。请求和响应的转换都在这个入口完成。

```go
func (s *OperationService) AuditAppeal(ctx context.Context, req *pb.AuditAppealRequest) (*pb.AuditAppealReply, error) {
    param := &biz.AuditAppealParam{
        AppealID: req.AppealID,
        ReviewID: req.ReviewID,
        Status:   req.Status,
        OpUser:   req.OpUser,
        OpReason: req.OpReason,
    }
    appealID, status, err := s.uc.CreateAudit(ctx, param)
    if err != nil {
        return nil, err
    }
    return &pb.AuditAppealReply{AppealID: appealID, Status: status}, nil
}
```

`opRemarks` 是协议中的可选字段，当前未转发到 Review。字段约束已写入 proto，当前 HTTP 和 gRPC 入口只注册了 `recovery.Recovery()`，尚未执行这些约束。

## 5. 配置并调用 Review 服务

**修改模板** [`internal/conf/conf.proto`](internal/conf/conf.proto)。在 `Bootstrap` 中加入 `Registry registry = 3`。在 `Data` 中定义以下嵌套消息和字段，并在文件级定义 `Registry`。

```proto
// 放入已有的 Data 消息内
message Review {
  string target = 1;
  bool plaintext = 2;
}
Review review = 3;
```

```proto
message Registry {
  message Consul {
    string address = 1;
    string scheme = 2;
  }
  Consul consul = 1;
}
```

当前源码的 `go_package` 为 `merchant-service/internal/conf;conf`。生成配置时按源文件相对路径输出，业务代码实际导入的是 `operation-service/internal/conf`。

```bash
make config
```

**生成产物** `internal/conf/conf.pb.go` 由配置 proto 重新生成。

**修改模板** [`internal/data/data.go`](internal/data/data.go)。将共享的 `Data` 改为持有 `reviewv1.ReviewClient`。让 `NewData` 接收这个客户端和 `*slog.Logger`，返回 `*Data`、清理函数和错误。客户端由新增的 `NewReviewServiceClient` 构造。

- 从 `conf.Data` 读取 `data.review.target`。对 `discovery:///review.service`，从 `conf.Registry` 取 Consul 地址和协议，将 `consul.New(client)` 交给 `kratosgrpc.WithDiscovery`。直连时使用 Review 服务的 gRPC 地址，例如 `127.0.0.1:9000`，并传入 `kratosgrpc.WithTimeout(0)`。
- 用 `plaintext` 控制传输方式。值为 `true` 时使用明文 gRPC，值为 `false` 时启用 TLS。
- 传入 `kratosgrpc.WithHealthCheck(false)`，用 `kratosgrpc.NewClient` 建立连接，再用 `reviewv1.NewReviewClient(conn)` 构造共享客户端。把关闭连接的函数一并返回给 Wire。

**手写** [`internal/data/operation.go`](internal/data/operation.go)。让 `NewOperationRepo` 接收 `*Data` 并返回 `biz.OperationRepo`。仓库负责把业务参数转换为下游 Review 的请求类型。

```go
func (r *OperationRepo) AuditAppeal(ctx context.Context, param *biz.AuditAppealParam) (int64, int32, error) {
    reply, err := r.data.reviewClient.AuditAppeal(ctx, &reviewv1.AuditAppealRequest{
        AppealID: param.AppealID,
        ReviewID: param.ReviewID,
        Status:   param.Status,
        OpUser:   param.OpUser,
        OpReason: param.OpReason,
    })
    if err != nil {
        return 0, 0, err
    }
    return reply.GetAppealID(), reply.GetStatus(), nil
}
```

[`configs/config.example.yaml`](configs/config.example.yaml) 提供可提交的配置模板。HTTP 和 gRPC 监听地址分别为 `0.0.0.0:8002` 和 `0.0.0.0:9002`，`data.database.source` 留空。审核由 Review 服务处理，本进程通过 `ReviewClient` 访问它。

```yaml
data:
  review:
    target: discovery:///review.service
    plaintext: true
registry:
  consul:
    address: 127.0.0.1:8500
    scheme: http
```

## 6. 注册服务并生成依赖注入

**手写** [`internal/biz/biz.go`](internal/biz/biz.go) 与 [`internal/service/service.go`](internal/service/service.go)，分别声明各自的 `ProviderSet`。在修改过的 `internal/data/data.go` 中更新已有的 `ProviderSet`。

| 所属文件 | 构造函数 |
| --- | --- |
| `internal/biz/biz.go` | `wire.NewSet(NewBusinessUsecase)` |
| `internal/service/service.go` | `wire.NewSet(NewOperationService)` |
| `internal/data/data.go` | `wire.NewSet(NewReviewServiceClient, NewData, NewOperationRepo)` |

从模板移除 `internal/biz/greeter.go`、`internal/biz/greeter_test.go` 和 `internal/service/greeter.go`，由上面新建的文件提供业务层和服务层的 `ProviderSet`。

**修改模板** [`internal/server/http.go`](internal/server/http.go) 和 [`internal/server/grpc.go`](internal/server/grpc.go)。把 API 导入改为 `operation-service/api/operation/v1`，服务器构造函数接收 `*service.OperationService`，注册调用分别改为 `v1.RegisterOperationHTTPServer(srv, operationer)` 和 `v1.RegisterOperationServer(srv, operationer)`。

**修改模板** [`cmd/operation-service/wire.go`](cmd/operation-service/wire.go)。让 `wireApp` 接收三类配置和日志，加入 `data.ProviderSet`，返回应用实例、清理函数和初始化错误。

```go
func wireApp(*conf.Server, *conf.Registry, *conf.Data, *slog.Logger) (*kratos.App, func(), error) {
    panic(wire.Build(data.ProviderSet, biz.ProviderSet, service.ProviderSet, server.ProviderSet, newApp))
}
```

**修改模板** [`cmd/operation-service/main.go`](cmd/operation-service/main.go)。配置扫描到 `conf.Bootstrap` 后，从中取出配置并调用注入函数。

```go
app, cleanup, err := wireApp(bc.Server, bc.Registry, bc.Data, logger)
if err != nil {
    panic(err)
}
defer cleanup()
```

```bash
go mod tidy
make generate
go test ./...
```

**生成产物** Wire 生成 `cmd/operation-service/wire_gen.go`，把 Review 客户端、仓库、业务层、服务层和两个服务器串起来。`go mod tidy` 整理依赖并更新 `go.mod` 和 `go.sum`。

## 7. 启动并验证

首次运行时，将示例复制为 `configs/config.yaml`。该文件由 Git 忽略，用于本地配置。默认配置要求 Review 服务在同一个 Consul 中注册为 `review.service`。本地联调时，也可以将 `data.review.target` 改成 Review 服务实际监听的 gRPC 地址。启动 Review 后，在项目根目录运行以下命令。

```bash
test -f configs/config.yaml || cp configs/config.example.yaml configs/config.yaml
go run ./cmd/operation-service -conf ./configs/config.yaml
```

将示例中的 `appealID` 和 `reviewID` 替换为 Review 服务中同一条待审核申诉对应的测试 ID。

```bash
curl --fail-with-body http://127.0.0.1:8002/o/v1/appeal/audit \
  -H 'Content-Type: application/protojson' \
  -H 'Accept: application/protojson' \
  -d '{"appealID":"101","reviewID":"202","status":20,"opUser":"运营员","opReason":"审核通过"}'
```

Review 审核成功时，HTTP 返回 `200`，响应示例为 `{"appealID":"101","status":20}`。gRPC 入口是 `127.0.0.1:9002` 上的 `api.operation.v1.Operation/AuditAppeal`。
