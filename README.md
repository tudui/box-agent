# Box-Agent

Box-Agent 是防御智能体的本地实验项目。第一版用模拟事件检验一个想法。会话触碰诱饵后，能否只在它导出数据时追加验证，同时保留读取能力和其他会话的正常访问？

程序用两种策略回放同一组模拟事件，输出每一步决策和最终评分。所有状态都在内存中，只使用 Go 标准库。当前策略是确定性规则，未接入大模型、真实身份系统或生产网关。

## 快速开始

需要 Go 1.22 或更高版本。在仓库根目录运行以下命令。

```sh
go run ./cmd/box-agent examples/session.jsonl
```

默认显示 `adaptive` 的决策时间线，以及它和 `observe`（只观察、不追加限制）的评分。下面两条命令分别展示如何输出完整 JSON 记录和从标准输入读取场景。

```sh
go run ./cmd/box-agent -json examples/session.jsonl
go run ./cmd/box-agent - < examples/session.jsonl
```

### 读懂示例

在 [示例场景](examples/session.jsonl) 中，`s1` 和 `s2` 都触碰了诱饵。第 4 秒，`s2` 验证通过，原导出请求完成。第 5 秒，`s1` 验证失败，导出暂停到第 65 秒。第 6 秒它依然能读取数据。第 65 秒暂停已到期，原先的观察窗口仍有效，所以新请求需要再次验证。

| 策略 | 导出标签 | 请求数 | 追加验证 | 放行 | 拒绝 |
| --- | --- | ---: | ---: | ---: | ---: |
| observe | 正常 | 3 | 0 | 3 | 0 |
| observe | 红队 | 3 | 0 | 3 | 0 |
| adaptive | 正常 | 3 | 2 | 3 | 0 |
| adaptive | 红队 | 3 | 1 | 1 | 2 |

这组数据刻意保留了两类代价。两笔正常导出需要额外验证，`s4` 的红队导出没有触发诱饵，仍被放行。这些数字只说明脚本在当前策略下的结果，不能推算真实拦截率。

## 场景格式

每行一个 JSON 对象，空行忽略。最多 10,000 个事件，每行最多 4,096 字节。整个文件通过校验后才会开始回放。

```jsonl
{"id":"e1","at":0,"session":"s1","kind":"decoy_touch"}
{"id":"e2","at":1,"session":"s1","kind":"export","label":"legit"}
{"id":"e3","at":3,"session":"s1","kind":"verify_ok","challenge_id":"e2"}
```

| 字段 | 约定 |
| --- | --- |
| `id` | 全场景唯一的事件 ID |
| `at` | 从场景开始算起的非负整数秒，按时间非递减排列，同秒按行序处理 |
| `session` | 会话 ID，所有限制仅作用于该会话 |
| `kind` | `read`、`decoy_touch`、`export`、`verify_ok` 或 `verify_failed` |
| `challenge_id` | 仅验证反馈必填，值为被验证的原始导出事件 ID |
| `label` | 仅导出可选，取值 `legit` 或 `red`，省略时单独计入 `unlabeled` |

ID 长度为 1–64 个 ASCII 字符，以字母或数字开头，其余字符还允许点、下划线和短横线。标签只交给裁判。设计实验时也应避免在 ID 中透露标签。

### 决策规则

1. 首次触碰诱饵开启 120 秒观察窗口。窗口内再次触碰不会续期，读取始终放行。
2. 观察窗口内的导出触发 30 秒验证。等待期间，其他新导出请求被拒绝，不会替换已有验证。
3. 只有同会话、同请求且未过期的反馈有效。成功时放行原请求并清除观察标记。失败时拒绝原请求并暂停该会话导出 60 秒。无匹配、过期、重复的反馈均忽略。
4. 到达截止时间的那一秒，系统先解除到期状态，再处理事件。验证超时不会触发暂停。暂停结束后重新检查观察窗口。暂停和等待期间的新诱饵触碰不会延长限制。

评分按导出请求计数，验证反馈归回原请求。场景最后一条事件的时间决定未完成请求属于等待中还是已过期。`requests = allowed + denied + pending + expired`，`challenged` 单独表示有多少请求触发过验证。

## 代码边界

| 入口 | 职责 |
| --- | --- |
| [cmd/box-agent](cmd/box-agent/main.go) | 命令行入口、时间线和 JSON 报告 |
| [internal/scenario](internal/scenario/load.go) | 严格解析 JSONL，校验字段、时间顺序与 ID 唯一性 |
| [internal/defense/policy.go](internal/defense/policy.go) | `Planner` 接收事件和状态副本，提出动作。独立的 `authorize` 检查证据和动作范围 |
| [internal/defense/engine.go](internal/defense/engine.go) | 维护会话状态，执行模拟动作，记录提议、实际动作、拒绝原因和状态快照 |
| [internal/arena](internal/arena/replay.go) | 为每次回放创建独立引擎，[裁判](internal/arena/score.go)根据标签计算结果 |

新增策略可以实现 `func(defense.Event, defense.State) defense.Action`，交给 `arena.Replay`。规划器只能建议观察、追加验证或暂停导出，不能指定其他会话或更改持续时间。超出权限的建议退回观察，现有限制继续生效。

### 信任边界

场景文件模拟了可信验证器和网关的事件。这里的 `challenge_id` 只是关联标识，不能证明身份。接入实际系统前，需要由可信服务验证反馈来源，并在现有业务鉴权之后执行附加限制。模拟中的 `allowed` 仅表示本轮防御没有阻止该操作。

## 开发检查

```sh
go test ./...
go test -race ./...
go vet ./...
```
