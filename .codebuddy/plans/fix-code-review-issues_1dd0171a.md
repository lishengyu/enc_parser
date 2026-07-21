---
name: fix-code-review-issues
overview: 修复代码审查中发现的全部问题：跨块 tail 与 buf 内存别名、TarGz 跨块 gzip 流式不可用、readFull 防死循环、CRLF 默认剥离、TarGz 错误传播、无效 io 导入占位、ParseReader 参数优先级歧义、无效测试，并补充对应回归测试，最后同步更新设计/需求文档。
todos:
  - id: fix-tail-alias-and-crlf
    content: engine.go 抽取 processChunk 闭包，修复 tail 别名并默认剥离 \r
    status: completed
  - id: add-finish-interface
    content: processor.go 新增 Finish 方法，plain.go/ssl.go 实现
    status: completed
    dependencies:
      - fix-tail-alias-and-crlf
  - id: rewrite-targz
    content: targz.go 改造为内存累积+Finish 解压，传播错误
    status: completed
    dependencies:
      - add-finish-interface
  - id: engine-finish-flow
    content: engine.go 增加 runFinish 并在主循环后收尾调用
    status: completed
    dependencies:
      - rewrite-targz
  - id: misc-fixes
    content: reader.go 防死循环、config.go WithStripCR、api.go 优先级、lineparser.go 清理
    status: completed
  - id: add-tests
    content: lineparser_test.go 修复无效测试并补充跨块/tar.gz/CRLF 回归测试
    status: completed
    dependencies:
      - engine-finish-flow
      - misc-fixes
  - id: sync-docs
    content: 同步更新设计文档与需求文档的接口与 CRLF 说明
    status: completed
    dependencies:
      - add-tests
---

## 用户需求

处理代码审查中发现的全部问题，覆盖严重、中等、轻微三个层级，并保持对外接口（import "lineparser"）稳定。

## 已澄清的关键决策

- TarGz 跨块修复方式：内存累积式（累积全部 gzip 字节，流结束时一次性解压+提取 tar；实现简单可靠，超大文件占内存，符合日志场景）。
- CRLF 处理：默认剥离行尾 \r，提供 WithStripCR(false) 可关闭。

## 核心修复内容

- 严重 1：修复跨块残片 tail 与复用缓冲 buf 的内存别名，避免数据损坏。
- 严重 2：修复 TarGz 处理器在块边界解压损坏/报错的问题，改为内存累积 + Finish 收尾一次性解压。
- 中等 3：readFull 增加 (0,nil) 防护，避免死循环。
- 中等 4：默认剥离 CRLF 行尾 \r，提供 WithStripCR 选项。
- 中等 5：TarGz 解压/提取错误向上传播，不再静默忽略。
- 轻微 6：删除 lineparser.go 中无意义的 io 导入与占位变量。
- 轻微 7：ParseReader 的位置 format 参数优先于 WithFormat，消除优先级歧义。
- 轻微 8：修复无效的 TestRegisteredFormatsInitiallyEmpty 测试。
- 补充相应回归测试，并同步更新设计文档与需求文档。

## 技术栈

- 语言：Go 1.24.5（module: lineparser）
- 结构：分层包 api（引擎/配置/切分/读取）→ processor（处理器/注册表），类型下沉至 processor 避免循环依赖
- 测试：标准 testing 包，table/单元测试用例

## 实现方案

### 1. tail 别名修复（严重）

在 `api/engine.go` 的 `ParseStream` 中抽取闭包 `processChunk(data []byte) error`，统一负责「拼接 tail → splitLines → 入行缓冲 → 批次回调」。关键：

```
lines, lastTail := splitLines(data, newline)
for _, line := range lines {
    if cfg.StripCR && len(line) > 0 && line[len(line)-1] == '\r' {
        line = line[:len(line)-1]
    }
    buffer = append(buffer, line)
    if len(buffer) >= cfg.LineBatchSize { /* callback + reset */ }
}
tail = append([]byte(nil), lastTail...) // 复制，断开与 buf 别名
```

主循环与收尾共用该闭包，确保别名修复在所有路径生效。

### 2. TarGz 内存累积（严重）+ 错误传播（中等 5）

- `processor/processor.go`：Processor 接口新增 `Finish(data []byte, state interface{}) ([]byte, error)`。
- `processor/plain.go`：实现 `Finish` 原样返回 data。
- `processor/ssl.go`：实现 `Finish`，用 state 中注入的 DecryptFunc 解密 data 并返回；缺函数时报错。
- `processor/targz.go`：
- `TarGzState` 仅保留 `gzipBuf bytes.Buffer`（删除死字段 `finalized`）。
- `Process`：将 data 写入 gzipBuf，返回 `nil, s, nil`（流式累积，无即时输出）。
- `Finish`：若 gzipBuf 为空直接返回 nil；否则 `gzip.NewReader(&s.gzipBuf)` 解压，`extractTarText` 提取常规文件内容（返回 error 并传播）。
- `extractTarText` 改为返回 `([]byte, error)`，对 `io.ReadAll(tr)` 错误显式返回。
- `api/engine.go` 增加 `runFinish(chain, states)`，按链顺序串联各处理器 Finish 输出（data 在线程间传递），结果交给 `processChunk` 收尾；在引擎主循环结束后、最终 flush 前调用。

### 3. readFull 防护（中等 3）

`api/reader.go` 内层循环：若 `Read` 返回 `(0, nil)`，跳出内层循环（`return total, nil`），由调用方按 `n==0` 正常结束，避免违反契约时的死循环。

### 4. CRLF 默认剥离（中等 4）

- `api/config.go`：config 增加 `StripCR bool`（defaultConfig 置 true）；新增 `WithStripCR(bool) Option`。
- 剥离逻辑在 `processChunk` 闭包中按行末位 `\r` 处理（见 1）。

### 5. ParseReader 优先级（轻微 7）

`api/api.go`：`ParseReader` 先应用 opts 再 `cfg.Format = format`，使位置参数权威。

### 6. 清理（轻微 6、8）

- `lineparser.go`：删除 `import "io"` 与 `var _ io.Reader`。
- `lineparser_test.go`：`TestRegisteredFormatsInitiallyEmpty` 改为断言 `len(formats)==0`（内置格式不在 registry map 中，初始为空符合预期）。

### 7. 测试补充

- 跨块不完整行：构造 chunkSize=4、输入 "ab\ncdefghij\n"，验证 tail 复制后拼接正确（["ab","cdefghij"]），覆盖别名 bug。
- TarGz 多块：测试内用 archive/tar + compress/gzip 构造大于 chunkSize 的 tar.gz，按小 chunkSize 解析，验证所有文件内容行被正确提取。
- CRLF：输入 "a\r\nb\r\n"，默认得到 ["a","b"]；WithStripCR(false) 得到 ["a\r","b\r"]。

## 架构影响

仅扩展 Processor 接口（新增 Finish 方法），所有内置处理器实现之；对外导出类型/函数保持不变，根包 lineparser 重导出无变化。`api → processor` 依赖方向不变。

## 目录结构与文件改动

```
lineparser/
├── api/
│   ├── engine.go     # [MODIFY] 抽取 processChunk 闭包（含 tail 复制+CRLF 剥离）；新增 runFinish；主循环后调用收尾
│   ├── reader.go     # [MODIFY] readFull 增加 (0,nil) 跳出防护
│   ├── config.go     # [MODIFY] 增加 StripCR 字段(default true) 与 WithStripCR Option
│   ├── api.go        # [MODIFY] ParseReader 先应用 opts 再设 cfg.Format（位置参数优先）
│   ├── splitter.go   # [不变] splitLines 保持不变（CRLF 在 engine 层处理）
│   └── types.go      # [不变]
├── processor/
│   ├── processor.go  # [MODIFY] Processor 接口新增 Finish(data, state) ([]byte, error)
│   ├── plain.go      # [MODIFY] 实现 Finish 原样返回 data
│   ├── ssl.go        # [MODIFY] 实现 Finish 用 state 的 DecryptFunc 解密 data
│   ├── targz.go      # [MODIFY] 改为内存累积；Process 累积、Finish 解压提取；删 finalized；extractTarText 返回 error
│   └── registry.go   # [不变] 内置链构建已适配（含 Finish 的新处理器）
├── lineparser.go     # [MODIFY] 删除 io 导入与占位变量
└── lineparser_test.go# [MODIFY] 修复无效测试；新增跨块残片/tar.gz多块/CRLF 用例
```

设计文档/需求文档：`设计文档_多格式文件行解析器.md`、`需求文档_多格式文件行解析器.md` [MODIFY] 同步 Processor 接口（Finish）、CRLF 默认行为、WithStripCR。

## 关键代码结构

```
// processor/processor.go
type Processor interface {
    FormatFlag() FileFormat
    Process(data []byte, state interface{}) (out []byte, newState interface{}, err error)
    // Finish 流结束时调用，data 为上一处理器 Finish 的输出；返回最终字节
    Finish(data []byte, state interface{}) (out []byte, err error)
}
```