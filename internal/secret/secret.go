package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

type Store interface {
	Put(key string, value []byte) error
	Get(key string) ([]byte, bool, error)
	Delete(key string) error
	List(prefix string) ([]string, error)
}

type EnvStore struct{ Prefix string }

func (e EnvStore) Put(key string, value []byte) error {
	return errors.New("env secret store is read-only")
}
func (e EnvStore) Delete(key string) error              { return errors.New("env secret store is read-only") }
func (e EnvStore) List(prefix string) ([]string, error) { return nil, nil }
func (e EnvStore) Get(key string) ([]byte, bool, error) {
	name := e.Prefix + strings.ToUpper(strings.NewReplacer("/", "_", ".", "_", "-", "_").Replace(key))
	if v := os.Getenv(name); v != "" {
		return []byte(v), true, nil
	}
	return nil, false, nil
}

type EncryptedFileStore struct {
	mu   sync.Mutex
	path string
	key  []byte
	data map[string]string
}

func NewEncryptedFileStore(path string) (*EncryptedFileStore, error) {
	if err:=privateRegularFile(path);err!=nil{return nil,err}
	key, err := resolveKey(filepath.Join(filepath.Dir(path), "secret.key"))
	if err != nil {
		return nil, err
	}
	s := &EncryptedFileStore{path: path, key: key, data: map[string]string{}}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	b, err := os.ReadFile(path)
	if err == nil {
		if err := json.Unmarshal(b, &s.data); err != nil { return nil,err }
		if s.data==nil{return nil,errors.New("invalid encrypted secret store")}
	} else if !os.IsNotExist(err){return nil,err}
	return s,nil
}
func privateRegularFile(path string)error{
 info,err:=os.Lstat(path);if os.IsNotExist(err){return nil};if err!=nil{return err}
 if !info.Mode().IsRegular()||runtime.GOOS!="windows"&&info.Mode().Perm()&0077!=0{return errors.New("credential file must be a private regular file")};return nil
}
func resolveKey(path string) ([]byte, error) {
 if err:=privateRegularFile(path);err!=nil{return nil,err}
	if raw := os.Getenv("PUL_SECRET_KEY"); raw != "" {
		if b, err := base64.StdEncoding.DecodeString(raw); err == nil && len(b) == 32 {
			return b, nil
		}
		sum := sha256.Sum256([]byte(raw))
		return sum[:], nil
	}
	if b, err := os.ReadFile(path); err == nil {
		decoded, err := hex.DecodeString(strings.TrimSpace(string(b)))
		if err != nil || len(decoded)!=32{return nil,errors.New("invalid existing secret key; refusing replacement")}
		return decoded,nil
	} else if !os.IsNotExist(err){return nil,err}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	f,err:=os.OpenFile(path,os.O_WRONLY|os.O_CREATE|os.O_EXCL,0600)
 if err!=nil{return nil,err}
 if _,err=f.WriteString(hex.EncodeToString(key));err==nil{err=f.Sync()}
 if closeErr:=f.Close();err==nil{err=closeErr}
 if err!=nil{return nil,err}
	return key, nil
}
func (s *EncryptedFileStore) Put(key string, value []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	enc, err := encrypt(s.key, value)
	if err != nil {
		return err
	}
	old,existed:=s.data[key];s.data[key]=enc
 if err:=s.save();err!=nil{if existed{s.data[key]=old}else{delete(s.data,key)};return err};return nil
}
func (s *EncryptedFileStore) Get(key string) ([]byte, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	enc, ok := s.data[key]
	if !ok {
		return nil, false, nil
	}
	b, err := decrypt(s.key, enc)
	return b, err == nil, err
}
func (s *EncryptedFileStore) Delete(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	old,existed:=s.data[key];delete(s.data,key)
 if err:=s.save();err!=nil{if existed{s.data[key]=old};return err};return nil
}
func (s *EncryptedFileStore) List(prefix string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []string{}
	for k := range s.data {
		if strings.HasPrefix(k, prefix) {
			out = append(out, k)
		}
	}
	return out, nil
}
func (s *EncryptedFileStore) save() error {
	b, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	f,err:=os.CreateTemp(filepath.Dir(s.path),".pul-vault-*");if err!=nil{return err}
 tmp:=f.Name();defer os.Remove(tmp)
 if _,err=f.Write(b);err==nil{err=f.Sync()};if closeErr:=f.Close();err==nil{err=closeErr};if err!=nil{return err}
 return os.Rename(tmp,s.path)
}
func encrypt(key, plain []byte) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, plain, nil)
	return base64.StdEncoding.EncodeToString(sealed), nil
}
func decrypt(key []byte, encoded string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(raw) < gcm.NonceSize() {
		return nil, fmt.Errorf("ciphertext too short")
	}
	nonce, data := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	return gcm.Open(nil, nonce, data, nil)
}
func Redact(s string) string {
	if s == "" {
		return ""
	}
	if len(s) <= 8 {
		return "***"
	}
	return s[:4] + "..." + s[len(s)-4:]
}
