package updater

import (
	"bytes"
	"context"
	"crypto/sha256"
	"debug/elf"
	"debug/macho"
	"debug/pe"
	"encoding/binary"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// makeValidELF 构造可被 debug/elf.NewFile 完整解析的最小 64 位 ELF 文件
func makeValidELF(machine elf.Machine) []byte {
	hdr := elf.Header64{
		Ident: [elf.EI_NIDENT]byte{
			0x7f, 'E', 'L', 'F',
			byte(elf.ELFCLASS64),
			byte(elf.ELFDATA2LSB),
			byte(elf.EV_CURRENT),
		},
		Type:      uint16(elf.ET_EXEC),
		Machine:   uint16(machine),
		Version:   uint32(elf.EV_CURRENT),
		Ehsize:    64,
		Phentsize: 56,
		Shentsize: 64,
	}
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.LittleEndian, &hdr)
	return buf.Bytes()
}

// makeValidMachO64 构造可被 debug/macho.NewFile 完整解析的最小 64 位 Mach-O 文件
func makeValidMachO64(cpu macho.Cpu) []byte {
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.LittleEndian, uint32(macho.Magic64))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(cpu))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0)) // subcpu
	_ = binary.Write(&buf, binary.LittleEndian, uint32(macho.TypeExec))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0)) // ncmd
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0)) // cmdsz
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0)) // flags
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0)) // reserved (64-bit)
	return buf.Bytes()
}

// makeValidMachOFat 构造可被 debug/macho.NewFatFile 完整解析的 macOS Universal 二进制
func makeValidMachOFat(cpus ...macho.Cpu) []byte {
	slices := make([][]byte, len(cpus))
	for i, cpu := range cpus {
		slices[i] = makeValidMachO64(cpu)
	}
	headerSize := uint32(8 + 20*len(cpus))
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.BigEndian, uint32(macho.MagicFat))
	_ = binary.Write(&buf, binary.BigEndian, uint32(len(cpus)))

	offset := headerSize
	for i, cpu := range cpus {
		_ = binary.Write(&buf, binary.BigEndian, uint32(cpu))
		_ = binary.Write(&buf, binary.BigEndian, uint32(0)) // subcpu
		_ = binary.Write(&buf, binary.BigEndian, offset)
		_ = binary.Write(&buf, binary.BigEndian, uint32(len(slices[i])))
		_ = binary.Write(&buf, binary.BigEndian, uint32(0)) // align
		offset += uint32(len(slices[i]))
	}
	for _, s := range slices {
		buf.Write(s)
	}
	return buf.Bytes()
}

// makeValidPE 构造可被 debug/pe.NewFile 完整解析的最小 Windows PE 文件
func makeValidPE(machine uint16) []byte {
	dos := make([]byte, 0x80)
	dos[0] = 'M'
	dos[1] = 'Z'
	binary.LittleEndian.PutUint32(dos[0x3c:0x40], 0x80)

	var buf bytes.Buffer
	buf.Write(dos)
	buf.Write([]byte{'P', 'E', 0, 0})
	fh := pe.FileHeader{
		Machine:              machine,
		NumberOfSections:     0,
		SizeOfOptionalHeader: 0,
	}
	_ = binary.Write(&buf, binary.LittleEndian, &fh)
	return buf.Bytes()
}

func TestValidateBinaryFormatAllPlatforms(t *testing.T) {
	// Linux ELF
	if err := validateBinaryFormat(makeValidELF(elf.EM_X86_64), "linux", "amd64"); err != nil {
		t.Fatalf("valid linux/amd64 ELF failed: %v", err)
	}
	if err := validateBinaryFormat(makeValidELF(elf.EM_AARCH64), "linux", "amd64"); err == nil {
		t.Fatalf("expected wrong ELF arch to fail")
	}
	if err := validateBinaryFormat(makeValidELF(elf.EM_X86_64)[:16], "linux", "amd64"); err == nil {
		t.Fatalf("expected truncated ELF to fail")
	}

	// macOS single & Universal Fat
	if err := validateBinaryFormat(makeValidMachO64(macho.CpuArm64), "darwin", "arm64"); err != nil {
		t.Fatalf("valid darwin/arm64 Mach-O failed: %v", err)
	}
	if err := validateBinaryFormat(makeValidMachO64(macho.CpuAmd64), "darwin", "arm64"); err == nil {
		t.Fatalf("expected wrong Mach-O arch to fail")
	}
	if err := validateBinaryFormat(makeValidMachO64(macho.CpuArm64)[:12], "darwin", "arm64"); err == nil {
		t.Fatalf("expected truncated Mach-O to fail")
	}
	fatBoth := makeValidMachOFat(macho.CpuAmd64, macho.CpuArm64)
	if err := validateBinaryFormat(fatBoth, "darwin", "arm64"); err != nil {
		t.Fatalf("valid macOS universal binary (arm64) failed: %v", err)
	}
	if err := validateBinaryFormat(fatBoth, "darwin", "amd64"); err != nil {
		t.Fatalf("valid macOS universal binary (amd64) failed: %v", err)
	}
	fatOnlyIntel := makeValidMachOFat(macho.CpuAmd64)
	if err := validateBinaryFormat(fatOnlyIntel, "darwin", "arm64"); err == nil {
		t.Fatalf("expected macOS universal binary missing arm64 slice to fail")
	}

	// Windows PE
	if err := validateBinaryFormat(makeValidPE(pe.IMAGE_FILE_MACHINE_AMD64), "windows", "amd64"); err != nil {
		t.Fatalf("valid windows/amd64 PE failed: %v", err)
	}
	if err := validateBinaryFormat(makeValidPE(pe.IMAGE_FILE_MACHINE_ARM64), "windows", "amd64"); err == nil {
		t.Fatalf("expected wrong PE arch to fail")
	}
	if err := validateBinaryFormat([]byte("MZtruncated"), "windows", "amd64"); err == nil {
		t.Fatalf("expected truncated PE with only MZ prefix to fail")
	}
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

	if _, _, err := u.DownloadAndVerify(context.Background(), emptySrv.URL, "", "linux", "amd64"); err == nil {
		t.Fatalf("expected empty chunked response to be rejected")
	}

	// 2. HTTP 200 的代理 HTML 错误页
	htmlSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html><body>502 Bad Gateway</body></html>"))
	}))
	defer htmlSrv.Close()

	if _, _, err := u.DownloadAndVerify(context.Background(), htmlSrv.URL, "", "linux", "amd64"); err == nil {
		t.Fatalf("expected HTML error page to be rejected")
	}
}

func TestApplyUpdateToTargetPreservesCurrentFileOnChecksumFailure(t *testing.T) {
	u := &Updater{httpClient: http.DefaultClient}

	amd64ELF := makeValidELF(elf.EM_X86_64)
	sum := sha256.Sum256(amd64ELF)
	sumHex := hex.EncodeToString(sum[:])

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Checksum-Sha256", sumHex)
		_, _ = w.Write(amd64ELF)
	}))
	defer srv.Close()

	target := filepath.Join(t.TempDir(), "pika-agent")
	original := []byte("original-binary-content")
	if err := os.WriteFile(target, original, 0755); err != nil {
		t.Fatal(err)
	}

	// 1. 预期摘要不匹配 -> 失败且目标文件保持原样
	badHex := "0000000000000000000000000000000000000000000000000000000000000000"
	if err := u.applyUpdateToTarget(context.Background(), srv.URL, badHex, "linux", "amd64", target); err == nil {
		t.Fatalf("expected checksum mismatch to fail")
	}
	afterFail, _ := os.ReadFile(target)
	if !bytes.Equal(afterFail, original) {
		t.Fatalf("target binary was modified on checksum failure")
	}

	// 2. 摘要匹配 -> 成功替换目标文件
	if err := u.applyUpdateToTarget(context.Background(), srv.URL, sumHex, "linux", "amd64", target); err != nil {
		t.Fatalf("expected valid update to succeed, got %v", err)
	}
	afterOK, _ := os.ReadFile(target)
	if !bytes.Equal(afterOK, amd64ELF) {
		t.Fatalf("target binary content does not match new ELF")
	}
}
