package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/lishengyu/enc_parser/lineparser"
	"github.com/lishengyu/enc_parser/lineparser/processor"
)

func main() {
	// 命令行参数定义
	format := flag.String("format", "plain", "文件格式 (plain, ssl, targz, ssl_targz, targz_ssl)")
	chunkSize := flag.Int("chunk-size", 0, "读取缓冲区大小（字节），默认 8MB")
	batchSize := flag.Int("batch-size", 0, "行批量回调大小，默认 4096")
	stripCR := flag.Bool("strip-cr", true, "是否剥离行尾 \\r（CRLF 兼容）")
	password := flag.String("password", "lishengyu2023", "SSL 解密密码（默认与 C 代码中的 DECRYPT_PASSWORD 一致）")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "用法: lineparser-cli [选项] <文件路径...>\n\n")
		fmt.Fprintf(os.Stderr, "解析一个或多个文件，按行读取并在回调中打印每行内容。\n\n")
		fmt.Fprintf(os.Stderr, "选项:\n")
		flag.PrintDefaults()
		fmt.Fprintf(os.Stderr, "\n支持的格式:\n")
		fmt.Fprintf(os.Stderr, "  plain       纯文本（默认）\n")
		fmt.Fprintf(os.Stderr, "  ssl         SSL 解密 (AES-256-CBC, OpenSSL EVP_BytesToKey/SHA1)\n")
		fmt.Fprintf(os.Stderr, "  targz       tar.gz 解压\n")
		fmt.Fprintf(os.Stderr, "  ssl_targz   SSL 解密后解压 tar.gz\n")
		fmt.Fprintf(os.Stderr, "  targz_ssl   tar.gz 解压后 SSL 解密\n")
		fmt.Fprintf(os.Stderr, "\n示例:\n")
		fmt.Fprintf(os.Stderr, "  lineparser-cli -format plain log.txt\n")
		fmt.Fprintf(os.Stderr, "  lineparser-cli -format targz data.tar.gz\n")
		fmt.Fprintf(os.Stderr, "  lineparser-cli -format ssl encrypted.bin\n")
		fmt.Fprintf(os.Stderr, "  lineparser-cli -format ssl -password '123456' encrypted.bin\n")
		fmt.Fprintf(os.Stderr, "  lineparser-cli -format ssl_targz -password 'mysecret' package.bin\n")
		fmt.Fprintf(os.Stderr, "  lineparser-cli -chunk-size=4096 -batch-size=100 *.txt\n")
	}
	flag.Parse()

	if flag.NArg() == 0 {
		flag.Usage()
		os.Exit(1)
	}

	// 解析格式参数
	fileFormat, err := parseFormat(*format)
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误: 不支持的格式 '%s'\n", *format)
		os.Exit(1)
	}

	// 构建选项
	opts := buildOptions(fileFormat, chunkSize, batchSize, stripCR, password)

	// 处理每个文件
	exitCode := 0
	for _, filePath := range flag.Args() {
		if err := processFile(filePath, opts...); err != nil {
			fmt.Fprintf(os.Stderr, "错误: 解析文件 '%s' 失败: %v\n", filePath, err)
			exitCode = 1
		}
	}
	os.Exit(exitCode)
}

// parseFormat 将格式名称字符串转换为 FileFormat 枚举值
func parseFormat(s string) (lineparser.FileFormat, error) {
	switch s {
	case "plain":
		return lineparser.FormatPlain, nil
	case "ssl":
		return lineparser.FormatSSL, nil
	case "targz":
		return lineparser.FormatTarGz, nil
	case "ssl_targz":
		return lineparser.FormatSSL_TarGz, nil
	case "targz_ssl":
		return lineparser.FormatTarGz_SSL, nil
	default:
		return lineparser.FormatUnknown, fmt.Errorf("未知格式: %s", s)
	}
}

// buildOptions 根据命令行参数构建 Option 列表
func buildOptions(fileFormat lineparser.FileFormat, chunkSize, batchSize *int, stripCR *bool, password *string) []lineparser.Option {
	opts := make([]lineparser.Option, 0, 5)
	opts = append(opts, lineparser.WithFormat(fileFormat))
	opts = append(opts, lineparser.WithStripCR(*stripCR))

	if *chunkSize > 0 {
		opts = append(opts, lineparser.WithChunkSize(*chunkSize))
	}
	if *batchSize > 0 {
		opts = append(opts, lineparser.WithLineBatchSize(*batchSize))
	}

	// SSL 格式需要解密函数 - 仅用于派生 key+iv，实际解密由 SSLDecryptProcessor 流式完成
	if fileFormat == lineparser.FormatSSL ||
		fileFormat == lineparser.FormatSSL_TarGz ||
		fileFormat == lineparser.FormatTarGz_SSL {
		pwd := *password
		opts = append(opts, lineparser.WithDecryptFunc(func(data []byte) ([]byte, error) {
			// 首次调用传 nil，返回 key||iv (48 bytes)
			if data == nil {
				key, iv := processor.EVPBytesToKey([]byte(pwd), 32, 16)
				out := make([]byte, 0, 48)
				out = append(out, key...)
				out = append(out, iv...)
				return out, nil
			}
			return nil, errors.New("unexpected data decryption call")
		}))
	}

	return opts
}

// processFile 解析单个文件，在回调中打印行号与内容
func processFile(filePath string, opts ...lineparser.Option) error {
	lineNo := 0
	fmt.Printf("=== 文件: %s ===\n", filePath)

	callback := func(lines []string) error {
		for _, line := range lines {
			lineNo++
			fmt.Printf("%6d: %s\n", lineNo, line)
		}
		return nil
	}

	if err := lineparser.ParseFile(filePath, callback, opts...); err != nil {
		return err
	}

	fmt.Printf("=== 结束: %s（共 %d 行）===\n\n", filePath, lineNo)
	return nil
}
