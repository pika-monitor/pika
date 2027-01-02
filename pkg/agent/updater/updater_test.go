package updater

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"testing"
)

func makeFakeELF(machine uint16) []byte {
	buf := make([]byte, 64)
	copy(buf[:4], []byte{0x7f, 'E', 'L', 'F'})
	buf[4] = 2 // 64-bit
	buf[5] = 1 // little-endian
	binary.LittleEndian.PutUint16(buf[18:20], machine)
	return buf
}

func TestDownloadAndVerifyRejectsEmptyAndErrorPage(t *testing.T) {
	u := &Updater{httpClient: http.DefaultClient}

	// 1. 未知长度（chunked）但实际为空的响应
	emptySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
	}))
	defer emptySrv.Close()

	if _, _, err := u.downloadAndVerify(context.Background(), emptySrv.URL, "", "linux", "amd64"); err == nil {
		t.Fatalf("expected empty chunked response to be rejected")
	}

	// 2. HTTP 200 的代理 HTML 错误页
	htmlSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html><body>502 Bad Gateway</body></html>"))
	}))
	defer htmlSrv.Close()

	if _, _, err := u.downloadAndVerify(context.Background(), htmlSrv.URL, "", "linux", "amd64"); err == nil {
		t.Fatalf("expected HTML error page to be rejected")
	}
}

func TestDownloadAndVerifyChecksArchAndSHA256(t *testing.T) {
	u := &Updater{httpClient: http.DefaultClient}

	arm64ELF := makeFakeELF(0xb7) // EM_AARCH64
	amd64ELF := makeFakeELF(0x3e) // EM_X86_64
	amd64Sum := sha256.Sum256(amd64ELF)
	amd64Hex := hex.EncodeToString(amd64Sum[:])

	// 1. 架构不匹配的 ELF 必须被拒绝
	wrongArchSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(arm64ELF)
	}))
	defer wrongArchSrv.Close()

	if _, _, err := u.downloadAndVerify(context.Background(), wrongArchSrv.URL, "", "linux", "amd64"); err == nil {
		t.Fatalf("expected mismatched ELF arch to be rejected")
	}

	// 2. SHA256 不匹配必须被拒绝
	goodSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Checksum-Sha256", amd64Hex)
		_, _ = w.Write(amd64ELF)
	}))
	defer goodSrv.Close()

	badHex := "0000000000000000000000000000000000000000000000000000000000000000"
	if _, _, err := u.downloadAndVerify(context.Background(), goodSrv.URL, badHex, "linux", "amd64"); err == nil {
		t.Fatalf("expected mismatched SHA256 checksum to be rejected")
	}

	// 3. 合法 ELF + 正确 SHA256（来自响应头）校验通过
	data, checksum, err := u.downloadAndVerify(context.Background(), goodSrv.URL, "", "linux", "amd64")
	if err != nil {
		t.Fatalf("expected valid ELF with matching checksum to pass, got %v", err)
	}
	if len(data) != len(amd64ELF) || len(checksum) != sha256.Size {
		t.Fatalf("unexpected data/checksum length: %d / %d", len(data), len(checksum))
	}
}
