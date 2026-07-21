package lineparser

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"errors"
	"strings"
	"testing"
)

func TestParsePlainText(t *testing.T) {
	input := "a\nb\nc\n"
	reader := strings.NewReader(input)

	var result []string
	err := ParseReader(reader, func(lines []string) error {
		result = append(result, lines...)
		return nil
	}, FormatPlain)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 3 || result[0] != "a" || result[1] != "b" || result[2] != "c" {
		t.Fatalf("expected [a b c], got %v", result)
	}
}

func TestParseNoTrailingNewline(t *testing.T) {
	input := "a\nb\nc"
	reader := strings.NewReader(input)

	var result []string
	err := ParseReader(reader, func(lines []string) error {
		result = append(result, lines...)
		return nil
	}, FormatPlain)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 3 || result[0] != "a" || result[1] != "b" || result[2] != "c" {
		t.Fatalf("expected [a b c], got %v", result)
	}
}

func TestParseEmptyFile(t *testing.T) {
	reader := strings.NewReader("")

	called := false
	err := ParseReader(reader, func(lines []string) error {
		called = true
		return nil
	}, FormatPlain)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if called {
		t.Fatal("expected no callback for empty file")
	}
}

func TestParseCrossChunkLongLine(t *testing.T) {
	// chunkSize=4, input "abc\ndef\n"
	// 第一个 chunk: "abc\n" -> 完整行 ["abc"], tail=""
	// 第二个 chunk: "def\n" -> 完整行 ["def"]
	input := "abc\ndef\n"
	reader := strings.NewReader(input)

	var result []string
	err := ParseReader(reader, func(lines []string) error {
		result = append(result, lines...)
		return nil
	}, FormatPlain, WithChunkSize(4))

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 2 || result[0] != "abc" || result[1] != "def" {
		t.Fatalf("expected [abc def], got %v", result)
	}
}

func TestParseCrossChunkLongLineBoundary(t *testing.T) {
	// chunkSize=3, input "ab\ncd\nef\n"
	// 第一个 chunk: "ab\n" -> ["ab"], tail=""
	// 第二个 chunk: "cd\n" -> ["cd"], tail=""
	// 第三个 chunk: "ef\n" -> ["ef"], tail=""
	input := "ab\ncd\nef\n"
	reader := strings.NewReader(input)

	var result []string
	err := ParseReader(reader, func(lines []string) error {
		result = append(result, lines...)
		return nil
	}, FormatPlain, WithChunkSize(3))

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 3 || result[0] != "ab" || result[1] != "cd" || result[2] != "ef" {
		t.Fatalf("expected [ab cd ef], got %v", result)
	}
}

func TestParseLineBatchTrigger(t *testing.T) {
	input := "a\nb\nc\n"
	reader := strings.NewReader(input)

	var batches [][]string
	err := ParseReader(reader, func(lines []string) error {
		batch := make([]string, len(lines))
		copy(batch, lines)
		batches = append(batches, batch)
		return nil
	}, FormatPlain, WithLineBatchSize(2))

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(batches) != 2 {
		t.Fatalf("expected 2 batches, got %d: %v", len(batches), batches)
	}
	if len(batches[0]) != 2 || batches[0][0] != "a" || batches[0][1] != "b" {
		t.Fatalf("first batch expected [a b], got %v", batches[0])
	}
	if len(batches[1]) != 1 || batches[1][0] != "c" {
		t.Fatalf("second batch expected [c], got %v", batches[1])
	}
}

func TestParseSSLDecryptMock(t *testing.T) {
	// 构造 AES-256-CBC 加密数据（空密钥）
	// 明文: "hello\nworld\n" (12 字节)，PKCS#7 填充到 16 字节（填充值 4）
	plaintext := []byte("hello\nworld\n")
	padded := pkcs7Pad(plaintext, 16)

	block, _ := aes.NewCipher(make([]byte, 32))
	iv := make([]byte, aes.BlockSize)
	mode := cipher.NewCBCEncrypter(block, iv)
	ciphertext := make([]byte, len(padded))
	mode.CryptBlocks(ciphertext, padded)

	reader := bytes.NewReader(ciphertext)

	var result []string
	err := ParseReader(reader, func(lines []string) error {
		result = append(result, lines...)
		return nil
	}, FormatSSL,
		WithDecryptFunc(func(data []byte) ([]byte, error) {
			// 协议：首次调用传 nil，返回 key||iv (48 bytes)
			if data == nil {
				keyIV := make([]byte, 48) // key 全零 (32B), iv 全零 (16B)
				return keyIV, nil
			}
			return nil, errors.New("unexpected call")
		}),
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 2 || result[0] != "hello" || result[1] != "world" {
		t.Fatalf("expected [hello world], got %v", result)
	}
}

func TestParseSSLDecryptMultiChunk(t *testing.T) {
	// 构造跨多个 chunk 的 AES-CBC 加密数据
	// 明文: "line1\nline2\nline3\nline4\n" (24 字节) + PKCS#7 填充到 32 字节
	plaintext := []byte("line1\nline2\nline3\nline4\n")
	padded := pkcs7Pad(plaintext, 16)

	block, _ := aes.NewCipher(make([]byte, 32))
	iv := make([]byte, aes.BlockSize)
	mode := cipher.NewCBCEncrypter(block, iv)
	ciphertext := make([]byte, len(padded))
	mode.CryptBlocks(ciphertext, padded)

	reader := bytes.NewReader(ciphertext)

	var result []string
	// chunkSize=16 强制分 2 个 chunk 解密
	err := ParseReader(reader, func(lines []string) error {
		result = append(result, lines...)
		return nil
	}, FormatSSL,
		WithChunkSize(16),
		WithDecryptFunc(func(data []byte) ([]byte, error) {
			if data == nil {
				keyIV := make([]byte, 48)
				return keyIV, nil
			}
			return nil, errors.New("unexpected call")
		}),
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 4 || result[0] != "line1" || result[1] != "line2" || result[2] != "line3" || result[3] != "line4" {
		t.Fatalf("expected [line1 line2 line3 line4], got %v", result)
	}
}

// pkcs7Pad 添加 PKCS#7 填充。
func pkcs7Pad(data []byte, blockSize int) []byte {
	padLen := blockSize - len(data)%blockSize
	out := make([]byte, len(data)+padLen)
	copy(out, data)
	for i := len(data); i < len(out); i++ {
		out[i] = byte(padLen)
	}
	return out
}

func TestParseSSLDecryptFuncNotSet(t *testing.T) {
	reader := strings.NewReader("some data\n")
	err := ParseReader(reader, func(lines []string) error {
		return nil
	}, FormatSSL)

	if err == nil {
		t.Fatal("expected ErrDecryptFuncRequired")
	}
	if !errors.Is(err, ErrDecryptFuncRequired) {
		t.Fatalf("expected ErrDecryptFuncRequired, got %v", err)
	}
}

func TestParseFormatNotRegistered(t *testing.T) {
	reader := strings.NewReader("some data\n")
	err := ParseReader(reader, func(lines []string) error {
		return nil
	}, CustomFormatStart)

	if err == nil {
		t.Fatal("expected ErrFormatNotRegistered")
	}
	if !errors.Is(err, ErrFormatNotRegistered) {
		t.Fatalf("expected ErrFormatNotRegistered, got %v", err)
	}
}

func TestParseUnknownFormatAsPlain(t *testing.T) {
	input := "hello\nworld\n"
	reader := strings.NewReader(input)

	var result []string
	err := ParseReader(reader, func(lines []string) error {
		result = append(result, lines...)
		return nil
	}, FormatUnknown)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 2 || result[0] != "hello" || result[1] != "world" {
		t.Fatalf("expected [hello world], got %v", result)
	}
}

func TestParseCallbackError(t *testing.T) {
	reader := strings.NewReader("a\nb\nc\n")
	err := ParseReader(reader, func(lines []string) error {
		return errors.New("callback failed")
	}, FormatPlain)

	if err == nil {
		t.Fatal("expected error from callback")
	}
}

func TestParseSingleLineNoNewline(t *testing.T) {
	input := "just one line"
	reader := strings.NewReader(input)

	var result []string
	err := ParseReader(reader, func(lines []string) error {
		result = append(result, lines...)
		return nil
	}, FormatPlain)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 1 || result[0] != "just one line" {
		t.Fatalf("expected [just one line], got %v", result)
	}
}

func TestParseEmptyLines(t *testing.T) {
	input := "a\n\nb\n"
	reader := strings.NewReader(input)

	var result []string
	err := ParseReader(reader, func(lines []string) error {
		result = append(result, lines...)
		return nil
	}, FormatPlain)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 3 || result[0] != "a" || result[1] != "" || result[2] != "b" {
		t.Fatalf("expected [a  b], got %v", result)
	}
}

func TestRegisteredFormatsInitiallyEmpty(t *testing.T) {
	formats := RegisteredFormats()
	if len(formats) != 0 {
		t.Fatalf("expected no registered formats initially, got %v", formats)
	}
}

func TestRegisteredFormatsAfterRegistration(t *testing.T) {
	before := len(RegisteredFormats())
	RegisterProcessorChain(101, ProcessorChain{})
	after := len(RegisteredFormats())
	if after != before+1 {
		t.Fatalf("expected %d registered formats, got %d", before+1, after)
	}
}

func TestParseCrossChunkIncompleteLine(t *testing.T) {
	// chunkSize=4, input "ab\ncdefghij\n"
	// chunk1 "ab\nc" -> line "ab", tail="c"
	// chunk2 "defg"  -> 拼接为 "cdefg"，无换行，tail 继续累积
	// chunk3 "hij\n" -> "cdefghij\n" -> line "cdefghij"
	input := "ab\ncdefghij\n"
	reader := strings.NewReader(input)

	var result []string
	err := ParseReader(reader, func(lines []string) error {
		result = append(result, lines...)
		return nil
	}, FormatPlain, WithChunkSize(4))

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	expected := []string{"ab", "cdefghij"}
	if len(result) != len(expected) || result[0] != expected[0] || result[1] != expected[1] {
		t.Fatalf("expected %v, got %v", expected, result)
	}
}

func TestParseTarGzMultiChunk(t *testing.T) {
	// 构造一个明显大于 chunkSize 的 tar.gz
	var raw bytes.Buffer
	gw := gzip.NewWriter(&raw)
	tw := tar.NewWriter(gw)
	content := []byte("alpha\nbeta\ngamma\n")
	if err := tw.WriteHeader(&tar.Header{Name: "f1.log", Mode: 0644, Size: int64(len(content)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(content); err != nil {
		t.Fatal(err)
	}
	content2 := []byte("delta\nepsilon\n")
	if err := tw.WriteHeader(&tar.Header{Name: "f2.log", Mode: 0644, Size: int64(len(content2)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(content2); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}

	reader := bytes.NewReader(raw.Bytes())
	var result []string
	err := ParseReader(reader, func(lines []string) error {
		result = append(result, lines...)
		return nil
	}, FormatTarGz, WithChunkSize(8))

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	expected := []string{"alpha", "beta", "gamma", "delta", "epsilon"}
	if len(result) != len(expected) {
		t.Fatalf("expected %v, got %v", expected, result)
	}
	for i := range expected {
		if result[i] != expected[i] {
			t.Fatalf("expected %v, got %v", expected, result)
		}
	}
}

func TestParseCRLFDefaultStrip(t *testing.T) {
	input := "a\r\nb\r\n"
	reader := strings.NewReader(input)

	var result []string
	err := ParseReader(reader, func(lines []string) error {
		result = append(result, lines...)
		return nil
	}, FormatPlain)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 2 || result[0] != "a" || result[1] != "b" {
		t.Fatalf("expected [a b], got %v", result)
	}
}

func TestParseCRLFKeep(t *testing.T) {
	input := "a\r\nb\r\n"
	reader := strings.NewReader(input)

	var result []string
	err := ParseReader(reader, func(lines []string) error {
		result = append(result, lines...)
		return nil
	}, FormatPlain, WithStripCR(false))

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 2 || result[0] != "a\r" || result[1] != "b\r" {
		t.Fatalf("expected [a\\r b\\r], got %v", result)
	}
}
