package auth

import "testing"

func TestHashPasswordRoundTrip(t *testing.T) {
	hash, err := HashPassword("Test@123456")
	if err != nil {
		t.Fatal(err)
	}
	if !VerifyPassword(hash, "Test@123456") {
		t.Fatal("正确口令校验失败")
	}
	if VerifyPassword(hash, "wrong") {
		t.Fatal("错误口令不应通过")
	}
}

func TestVerifyPasswordRejectsMalformed(t *testing.T) {
	for _, s := range []string{"", "pbkdf2_sha256$abc", "md5$1$a$b"} {
		if VerifyPassword(s, "anything") {
			t.Fatalf("畸形哈希不应通过: %s", s)
		}
	}
}
