package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

const secretPath = "data/abyss.key"
const secretPrefix = "gcm1:"

var localCipher cipher.AEAD

func prepareData() error {
	st, err := os.Lstat("data")
	if err != nil {
		return err
	}
	if !st.IsDir() || st.Mode().Perm()&0077 != 0 || st.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return errors.New("data 必须是当前用户所有的私有目录，请检查所有者并执行 chmod 700 data")
	}
	for _, path := range []string{"data/panel.db", "data/panel.db-wal", "data/panel.db-shm", "data/https.key", "data/https.crt"} {
		if err := checkNewPath(path); err != nil {
			return err
		}
	}
	return nil
}

func initSecrets() error {
	localCipher = nil
	a.c.AutoPanel = false
	if _, err := os.Lstat(secretPath); os.IsNotExist(err) {
		var used bool
		if err := a.db.QueryRow("SELECT EXISTS(SELECT 1 FROM events WHERE sealed LIKE 'gcm1:%')").Scan(&used); err != nil {
			return err
		}
		if used || strings.HasPrefix(a.login.Key, secretPrefix) {
			return errors.New("缺少 data/abyss.key，请从原面板备份恢复密钥，或使用新的 -home 目录")
		}
		key := make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			return err
		}
		f, err := os.OpenFile(secretPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY|unix.O_NOFOLLOW, 0600)
		if err != nil {
			return err
		}
		if _, err = f.Write(key); err == nil {
			err = f.Sync()
		}
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return err
		}
	}
	f, err := os.OpenFile(secretPath, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	info := st.Sys().(*syscall.Stat_t)
	if !st.Mode().IsRegular() || st.Size() != 32 || st.Mode().Perm()&0077 != 0 || info.Uid != uint32(os.Geteuid()) || info.Nlink != 1 {
		return fmt.Errorf("%s 必须是当前用户所有的 32 字节密钥文件，权限应为 0600", secretPath)
	}
	key := make([]byte, 32)
	if _, err = io.ReadFull(f, key); err != nil {
		return err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return err
	}
	localCipher, err = cipher.NewGCMWithRandomNonce(block)
	return err
}

// Windows DPAPI records have no prefix and cannot be opened on Linux.
// A failed authentication must never turn ciphertext into a log message.
func protect(s string, decrypt bool) (string, error) {
	if s == "" || localCipher == nil {
		return "", errInvalid
	}
	if !decrypt {
		raw := localCipher.Seal(nil, nil, []byte(s), []byte(secretPrefix))
		return secretPrefix + base64.RawStdEncoding.EncodeToString(raw), nil
	}
	encoded, ok := strings.CutPrefix(s, secretPrefix)
	if !ok {
		return "", errors.New("密文格式不兼容，请重新录入密钥")
	}
	raw, err := base64.RawStdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	plain, err := localCipher.Open(nil, nil, raw, []byte(secretPrefix))
	return string(plain), err
}
