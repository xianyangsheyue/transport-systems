package auth

import (
	"crypto/md5"
	"encoding/hex"
	"sync"
	"testing"
	"time"
)

func TestManagerLifecycleAndExpiration(t *testing.T) {
	mgr := NewManager(50 * time.Millisecond)

	token, expires, err := mgr.Create(1, "admin", "admin")
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if len(token) != 64 {
		t.Fatalf("expected 64-hex-char token, got len=%d", len(token))
	}
	if !expires.After(time.Now()) {
		t.Fatalf("expected expires in the future")
	}

	sess, ok := mgr.Get(token)
	if !ok {
		t.Fatalf("expected valid session")
	}
	if sess.UserID != 1 || sess.Username != "admin" || sess.Role != "admin" {
		t.Fatalf("unexpected session: %+v", sess)
	}

	// 删除后立即失效
	mgr.Delete(token)
	if _, ok := mgr.Get(token); ok {
		t.Fatalf("expected deleted session to be invalid")
	}

	// 过期后自动失效
	token2, _, err := mgr.Create(2, "analyst", "analyst")
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	time.Sleep(70 * time.Millisecond)
	if _, ok := mgr.Get(token2); ok {
		t.Fatalf("expected expired session to be invalid")
	}
}

func TestManagerConcurrentAccess(t *testing.T) {
	mgr := NewManager(time.Minute)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			tok, _, err := mgr.Create(id, "user", "analyst")
			if err != nil {
				t.Errorf("Create failed: %v", err)
				return
			}
			if _, ok := mgr.Get(tok); !ok {
				t.Errorf("Get failed for newly created token")
			}
			mgr.Delete(tok)
		}(i)
	}
	wg.Wait()
}

func TestPasswordHashAndVerify(t *testing.T) {
	hash, err := HashPassword("s3cr3t-pass")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	if hash == "s3cr3t-pass" {
		t.Fatalf("hash must not equal plaintext")
	}

	ok, needsUpgrade := VerifyPassword(hash, "s3cr3t-pass")
	if !ok || needsUpgrade {
		t.Fatalf("expected bcrypt verify=(true, false), got (%v, %v)", ok, needsUpgrade)
	}

	ok, needsUpgrade = VerifyPassword(hash, "wrong-pass")
	if ok || needsUpgrade {
		t.Fatalf("expected wrong password=(false, false), got (%v, %v)", ok, needsUpgrade)
	}

	// 验证旧版 MD5 哈希兼容与升级标记
	sum := md5.Sum([]byte("admin123"))
	legacy := hex.EncodeToString(sum[:])

	ok, needsUpgrade = VerifyPassword(legacy, "admin123")
	if !ok || !needsUpgrade {
		t.Fatalf("expected legacy md5 verify=(true, true), got (%v, %v)", ok, needsUpgrade)
	}

	ok, needsUpgrade = VerifyPassword(legacy, "wrong")
	if ok || needsUpgrade {
		t.Fatalf("expected wrong legacy md5=(false, false), got (%v, %v)", ok, needsUpgrade)
	}

	// 空值或非法哈希必须拒绝
	if ok, _ := VerifyPassword("", "admin123"); ok {
		t.Fatalf("empty hash must fail")
	}
	if ok, _ := VerifyPassword("not-a-hash", "not-a-hash"); ok {
		t.Fatalf("plain string hash must fail")
	}
}
