# lineparser — 多格式文件行解析器

[![Go Version](https://img.shields.io/badge/Go-1.24%2B-blue)](https://go.dev/)
[![Go Module](https://img.shields.io/badge/module-github.com%2Flishengyu%2Fenc__parser%2Flineparser-green)](.)

通用 Go 语言库，支持多格式文件的按行解析。通过枚举值指定文件格式，库自动执行对应的预处理（解密、解压缩等），然后按行切分并通过回调输出。

## 特性

- **多种格式支持**：纯文本、SSL 加密（AES-256-CBC）、tar.gz 压缩，以及它们的复合组合
- **流式处理**：分块读取，边读边解析，内存占用仅 O(chunkSize)
- **跨块行拼接**：自动处理跨数据块的不完整行
- **行缓冲回调**：可配置批次大小，防止单次回调数据量过大
- **CRLF 兼容**：默认剥离 `\r`，可用 `WithStripCR(false)` 关闭
- **易扩展**：实现 `Processor` 接口并注册即可新增格式
- **CLI 工具**：内置命令行工具，开箱即用

## 安装

```bash
# 作为库引用
go get github.com/boycent/enc_parser/lineparser

# 安装 CLI 工具
go install github.com/lishengyu/enc_parser/lineparser/cmd/lineparser-cli@latest
```

## 快速开始

### 作为库使用

```go
package main

import (
    "fmt"
    "log"

    "github.com/lishengyu/enc_parser/lineparser"
)

func main() {
    err := lineparser.ParseFile("readme.txt",
        func(lines []string) error {
            for _, line := range lines {
                fmt.Println(line)
            }
            return nil
        },
        lineparser.WithFormat(lineparser.FormatPlain),
    )
    if err != nil {
        log.Fatal(err)
    }
}
```

### 使用 CLI 工具

```bash
# 纯文本
lineparser-cli -format plain log.txt

# tar.gz 压缩
lineparser-cli -format targz data.tar.gz

# SSL 加密（OpenSSL EVP_BytesToKey + AES-256-CBC）
lineparser-cli -format ssl encrypted.bin
lineparser-cli -format ssl -password '123456' encrypted.bin

# 复合格式
lineparser-cli -format ssl_targz -password 'mysecret' package.bin

# 自定义参数
lineparser-cli -chunk-size=4096 -batch-size=100 *.txt
```

## 支持的格式

| 枚举常量 | 值 | 说明 | 处理器链 |
|----------|-----|------|---------|
| `FormatPlain` | 1 | 纯文本 | 空链（透传） |
| `FormatSSL` | 2 | SSL 加密 | `[SSLDecryptProcessor]` |
| `FormatTarGz` | 3 | tar.gz 压缩 | `[TarGzProcessor]` |
| `FormatSSL_TarGz` | 4 | SSL 加密 → tar.gz 压缩 | `[SSLDecryptProcessor, TarGzProcessor]` |
| `FormatTarGz_SSL` | 5 | tar.gz 压缩 → SSL 加密 | `[TarGzProcessor, SSLDecryptProcessor]` |

## API 总览

### 入口函数

```go
func ParseFile(filePath string, callback LineCallback, opts ...Option) error
func ParseReader(reader io.Reader, callback LineCallback, format FileFormat, opts ...Option) error
```

### 配置选项

```go
func WithFormat(format FileFormat) Option          // 指定格式
func WithChunkSize(size int) Option                // 分块大小，默认 8MB
func WithLineBatchSize(size int) Option            // 行批次大小，默认 4096
func WithDecryptFunc(fn DecryptFunc) Option        // SSL 解密函数
func WithStripCR(strip bool) Option                // 剥离 \r，默认 true
```

### 类型定义

```go
type FileFormat int
type LineCallback func(lines []string) error
type DecryptFunc func(encrypted []byte) ([]byte, error)
type Option func(*config)
```

### 扩展注册

```go
func RegisterProcessorChain(format FileFormat, chain ProcessorChain)
func RegisteredFormats() []FileFormat
```

## 完整示例

### SSL 加密文件

```go
err := lineparser.ParseFile("data.enc", callback,
    lineparser.WithFormat(lineparser.FormatSSL),
    lineparser.WithDecryptFunc(func(enc []byte) ([]byte, error) {
        // 派生 key+iv：首次调用传 nil，返回 key||iv (48 bytes)
        // 实际解密由库内部流式完成
        key, iv := evpBytesToKey([]byte("password"), 32, 16)
        return append(key, iv...), nil
    }),
)
```

> `DecryptFunc` 协议：首次调用传 `nil`，返回 `key||iv` 共 48 字节。库内部使用 Go 标准库 `crypto/aes` 做流式 CBC 解密，无需自行处理 AES 加解密。

### tar.gz 压缩文件

```go
err := lineparser.ParseFile("logs.tar.gz", callback,
    lineparser.WithFormat(lineparser.FormatTarGz),
)
```

### 自定义格式

```go
const FormatMyFmt = lineparser.FileFormat(100)

type myProcessor struct{}

func (p *myProcessor) FormatFlag() lineparser.FileFormat { return FormatMyFmt }
func (p *myProcessor) InitState(cfg interface{}) interface{} { return nil }
func (p *myProcessor) Process(data []byte, state interface{}) ([]byte, interface{}, error) {
    return data, nil, nil
}
func (p *myProcessor) Finish(data []byte, state interface{}) ([]byte, error) {
    return data, nil
}

func init() {
    lineparser.RegisterProcessorChain(FormatMyFmt, lineparser.ProcessorChain{&myProcessor{}})
}
```

## 架构

```
lineparser (根包)          ← import "github.com/lishengyu/enc_parser/lineparser"
  ├── api/                 ← API 层 + 引擎层
  │   ├── api.go           ← ParseFile / ParseReader 入口
  │   ├── config.go        ← 配置结构体 + Option 实现
  │   ├── engine.go        ← ParseStream 主循环 + 错误定义
  │   ├── reader.go        ← 分块读取 readFull
  │   └── splitter.go      ← 按行切分 splitLines
  └── processor/           ← 处理器层（仅依赖标准库）
      ├── types.go         ← FileFormat / LineCallback / DecryptFunc 定义
      ├── processor.go     ← Processor 接口 + ProcessorChain
      ├── registry.go      ← 全局注册表
      ├── plain.go         ← 纯文本处理器
      ├── ssl.go           ← SSL 流式解密处理器（AES-256-CBC）
      └── targz.go         ← tar.gz 流式解压处理器

cmd/lineparser-cli/        ← CLI 工具
  ├── main.go
  └── Makefile
```

### 核心流程

```
ParseFile("data.enc", callback, WithFormat(FormatSSL), WithDecryptFunc(fn))
  │
  └─ ParseStream (engine.go)
       │
       ├─ GetProcessorChain(FormatSSL) → [SSLDecryptProcessor]
       ├─ InitState → 注入 DecryptFunc
       │
       └─ 主循环：
            ├─ readFull(buf)         ← 分块读取 (8MB)
            ├─ SSLDecryptProcessor.Process(data)  ← 流式 CBC 解密
            ├─ splitLines(data, '\n') ← 按行切分
            └─ callback(lines)        ← 回调输出
```

### 内存模型

| 组件 | 内存 | 说明 |
|------|------|------|
| 读取缓冲区 | O(chunkSize) | 默认 8MB |
| SSL 解密 | O(chunkSize) | 流式 CBC，不累积 |
| TarGz 解压 | O(pipe 缓冲) | ~64KB，解压中直接回调 |
| 行缓冲 | O(batchSize × 行长度) | 默认 ~几百 KB |
| **峰值** | **O(chunkSize)** | 与文件大小无关 |

## 处理器接口

```go
type Processor interface {
    FormatFlag() FileFormat
    InitState(cfg interface{}) interface{}
    Process(data []byte, state interface{}) (out []byte, newState interface{}, err error)
    Finish(data []byte, state interface{}) (out []byte, err error)
}
```

- `InitState`：引擎调用，传入 `*InitConfig`，返回初始 state
- `Process`：每个数据块调用一次，返回处理后的数据
- `Finish`：流结束时调用一次，用于输出累积结果

## 内置处理器详情

### SSLDecryptProcessor

- 流式 AES-256-CBC 解密，内存 O(chunkSize)
- 使用 carry 机制延迟末块输出，`Finish` 时去除 PKCS#7 填充
- `DecryptFunc` 协议：首次调用传 `nil` 返回 `key||iv` (48 bytes)

### TarGzProcessor

- 使用 `io.Pipe` 流式解压，内存 O(pipe 缓冲区)
- 解压过程中直接按行回调，不累积整个解压内容
- 提取 tar 中所有常规文件内容

## 测试

```bash
go test ./... -count=1
```

覆盖场景：纯文本、跨行长行、空文件、CRLF、SSL 解密（单块/多块）、tar.gz 多块、格式注册、错误处理等 20 个测试用例。

## 边界情况

| 场景 | 行为 |
|------|------|
| 空文件 | 无回调，返回 nil |
| 无末尾换行 | 最后残片作为一行回调 |
| 单行跨多块 | tail 拼接机制 |
| CRLF 行尾 | 默认剥离 `\r` |
| SSL 未设置解密函数 | 返回 `ErrDecryptFuncRequired` |
| 格式未注册 | 返回 `ErrFormatNotRegistered` |
| FormatUnknown | 视为 FormatPlain |

## 协议

[MIT](LICENSE)
