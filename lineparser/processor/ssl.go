package processor

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha1"
	"errors"
	"fmt"
)

// SSLState 是 SSLDecryptProcessor 的流式解密状态。
type SSLState struct {
	DecryptFn  DecryptFunc
	block      cipher.Block
	iv         []byte
	ivReady    bool
	prevCipher []byte // 上一个密文 chunk 的最后 16 字节，作为当前 chunk 的 IV
	carry      []byte // 上一个 chunk 保留的末 16B 明文（已解密，可能含 PKCS#7 填充）
}

// SSLDecryptProcessor SSL 解密处理器。
// 流式 CBC 解密，内存占用 O(chunkSize)，不随文件大小增长。
type SSLDecryptProcessor struct{}

func (p *SSLDecryptProcessor) FormatFlag() FileFormat { return FormatSSL }

// InitState 初始化 SSL 解密状态。
// cfg 应为 InitConfig 类型，其中 DecryptFn 字段为密钥派生函数。
func (p *SSLDecryptProcessor) InitState(cfg interface{}) interface{} {
	if ic, ok := cfg.(*InitConfig); ok && ic.DecryptFn != nil {
		return &SSLState{DecryptFn: ic.DecryptFn}
	}
	// 兼容直接传入 DecryptFunc 的情况
	if fn, ok := cfg.(DecryptFunc); ok {
		return &SSLState{DecryptFn: fn}
	}
	return &SSLState{}
}

func (p *SSLDecryptProcessor) Process(data []byte, state interface{}) ([]byte, interface{}, error) {
	s, ok := state.(*SSLState)
	if !ok || s.DecryptFn == nil {
		return nil, state, fmt.Errorf("ssl decrypt: decrypt function not injected")
	}
	if len(data) == 0 {
		return nil, s, nil
	}
	if len(data)%aes.BlockSize != 0 {
		return nil, s, fmt.Errorf("ssl decrypt: data length %d is not multiple of AES block size %d", len(data), aes.BlockSize)
	}

	if !s.ivReady {
		key, iv, err := deriveKeyIV(s.DecryptFn)
		if err != nil {
			return nil, s, fmt.Errorf("ssl decrypt: %w", err)
		}
		block, err := aes.NewCipher(key)
		if err != nil {
			return nil, s, fmt.Errorf("ssl decrypt: aes.NewCipher: %w", err)
		}
		s.block = block
		s.iv = iv
		s.ivReady = true
	}

	var ivUse []byte
	if s.prevCipher != nil {
		ivUse = s.prevCipher
	} else {
		ivUse = s.iv
	}

	mode := cipher.NewCBCDecrypter(s.block, ivUse)
	out := make([]byte, len(data))
	mode.CryptBlocks(out, data)

	s.prevCipher = make([]byte, aes.BlockSize)
	copy(s.prevCipher, data[len(data)-aes.BlockSize:])

	prevCarry := s.carry
	s.carry = make([]byte, aes.BlockSize)
	copy(s.carry, out[len(out)-aes.BlockSize:])

	if prevCarry != nil {
		outToSend := make([]byte, 0, len(prevCarry)+len(out)-aes.BlockSize)
		outToSend = append(outToSend, prevCarry...)
		outToSend = append(outToSend, out[:len(out)-aes.BlockSize]...)
		return outToSend, s, nil
	}
	if len(out) > aes.BlockSize {
		return out[:len(out)-aes.BlockSize], s, nil
	}
	return nil, s, nil
}

func (p *SSLDecryptProcessor) Finish(data []byte, state interface{}) ([]byte, error) {
	s, ok := state.(*SSLState)
	if !ok || s.DecryptFn == nil {
		return nil, fmt.Errorf("ssl decrypt: decrypt function not injected")
	}

	if !s.ivReady && len(data) > 0 {
		key, iv, err := deriveKeyIV(s.DecryptFn)
		if err != nil {
			return nil, fmt.Errorf("ssl decrypt: %w", err)
		}
		block, err := aes.NewCipher(key)
		if err != nil {
			return nil, fmt.Errorf("ssl decrypt: aes.NewCipher: %w", err)
		}
		s.block = block
		s.iv = iv
		s.ivReady = true
	}

	if s.carry == nil && len(data) > 0 {
		if len(data)%aes.BlockSize != 0 {
			return nil, fmt.Errorf("ssl decrypt: data length %d is not multiple of AES block size %d", len(data), aes.BlockSize)
		}
		var ivUse []byte
		if s.prevCipher != nil {
			ivUse = s.prevCipher
		} else {
			ivUse = s.iv
		}
		mode := cipher.NewCBCDecrypter(s.block, ivUse)
		out := make([]byte, len(data))
		mode.CryptBlocks(out, data)
		return pkcs7Unpad(out)
	}

	finalData := s.carry
	if finalData == nil {
		finalData = make([]byte, 0, len(data))
	}
	if len(data) > 0 {
		if len(data)%aes.BlockSize != 0 {
			return nil, fmt.Errorf("ssl decrypt: data length %d is not multiple of AES block size %d", len(data), aes.BlockSize)
		}
		mode := cipher.NewCBCDecrypter(s.block, s.prevCipher)
		decData := make([]byte, len(data))
		mode.CryptBlocks(decData, data)
		finalData = append(finalData, decData...)
	}
	if len(finalData) == 0 {
		return nil, nil
	}
	return pkcs7Unpad(finalData)
}

func deriveKeyIV(fn DecryptFunc) (key, iv []byte, err error) {
	out, err := fn(nil)
	if err != nil {
		return nil, nil, err
	}
	if len(out) < 48 {
		return nil, nil, fmt.Errorf("expected 48 bytes (key+iv) from DecryptFunc, got %d", len(out))
	}
	return out[:32], out[32:48], nil
}

func pkcs7Unpad(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, errors.New("empty data")
	}
	padLen := int(data[len(data)-1])
	if padLen == 0 || padLen > aes.BlockSize {
		return nil, fmt.Errorf("invalid padding length %d (last byte 0x%02x), possible causes: wrong password or corrupted data", padLen, data[len(data)-1])
	}
	for i := 0; i < padLen; i++ {
		if data[len(data)-1-i] != byte(padLen) {
			return nil, fmt.Errorf("invalid padding bytes at offset %d: expected 0x%02x, got 0x%02x", i, byte(padLen), data[len(data)-1-i])
		}
	}
	return data[:len(data)-padLen], nil
}

// EVPBytesToKey 实现 OpenSSL 的 EVP_BytesToKey 密钥派生算法。
func EVPBytesToKey(password []byte, keyLen, ivLen int) (key, iv []byte) {
	buf := make([]byte, 0, keyLen+ivLen+sha1.Size)
	var lastHash []byte
	for len(buf) < keyLen+ivLen {
		h := sha1.New()
		h.Write(lastHash)
		h.Write(password)
		lastHash = h.Sum(nil)
		buf = append(buf, lastHash...)
	}
	return buf[:keyLen], buf[keyLen : keyLen+ivLen]
}
